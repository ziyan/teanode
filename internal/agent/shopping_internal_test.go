package agent

import (
	"bytes"
	"context"
	"image"
	"image/jpeg"
	"strings"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/agent/tools/websearch"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/db/dbtest"
	"github.com/ziyan/teanode/internal/linkpreview"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/push"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// A receipt is one system: reading a receipt from a mail queues the shopping
// match, and the match checks off the item the receipt bought, at the
// merchant's price, and leaves alone an item for another store, which the
// model is never shown.
func TestEveryReceiptChecksOffWhatTheShoppingListsNeeded(t *testing.T) {
	shoppingAnswer := `{"shoppingMatches": [{"lineNumber": 3, "itemNumber": 1, "quantity": "", "isSure": true}]}`
	fixture, model := receiptJobFixture(t, inventedReceiptAnswer, shoppingAnswer)
	var peachesId, toothpasteId string
	var mailbox *models.Mailbox
	var mail *models.Mail
	dbtest.RunTransactionOn(t, fixture.database, func(tx db.Transaction) {
		dbtest.GrantPermission(t, tx, fixture.owner.ID, models.PermissionShoppingUse)
		list, err := tx.CreateShoppingList(fixture.owner.ID, "Groceries")
		if err != nil {
			t.Fatalf("CreateShoppingList: %s", err)
		}
		items, _, err := tx.AddShoppingItems(fixture.owner.ID, list.ID, []*models.ShoppingItem{
			{ItemDescription: "Peaches", NeededQuantity: "1"},
			{ItemDescription: "Toothpaste", StoreName: "Elsewhere Pharmacy"},
		})
		if err != nil {
			t.Fatalf("AddShoppingItems: %s", err)
		}
		peachesId, toothpasteId = items[0].ID, items[1].ID
		if mailbox, err = tx.CreateMailbox(&models.Mailbox{UserID: fixture.owner.ID, Name: "Personal", Agent: &models.AgentMailbox{Granted: true}}); err != nil {
			t.Fatalf("CreateMailbox: %s", err)
		}
		if mail, err = tx.CreateMail(&models.Mail{Subject: "Your receipt", From: "receipts@example.com", Kind: models.MailKindIncoming}, nil); err != nil {
			t.Fatalf("CreateMail: %s", err)
		}
	})
	if err := fixture.worker.settings.Storage.Put(t.Context(), mail.ID, []string{"From: receipts@example.com", "Subject: Your receipt", "Content-Type: text/plain"}, []byte(inventedReceiptEmail)); err != nil {
		t.Fatalf("Put: %s", err)
	}
	if err := fixture.worker.runReadReceipt(t.Context(), fixture.receiptJobRun(mailbox, mail.ID)); err != nil {
		t.Fatalf("runReadReceipt: %s", err)
	}
	receipts := fixture.receipts(t)
	if len(receipts) != 1 {
		t.Fatalf("%d receipts", len(receipts))
	}
	if got := dbtest.QueryString(t, fixture.database, `SELECT count(*)::text FROM "agent_job" WHERE "kind" = 'match_shopping' AND "subject_id" = '`+receipts[0].ID+`'`); got != "1" {
		t.Fatalf("the receipt queued %s shopping matches, want 1", got)
	}

	run := fixture.run()
	run.Job = &models.AgentJob{ID: "job-shopping", AgentID: fixture.agent.ID, Kind: models.AgentJobMatchShopping, SubjectID: receipts[0].ID}
	if err := fixture.worker.runMatchShopping(t.Context(), run); err != nil {
		t.Fatalf("runMatchShopping: %s", err)
	}
	dbtest.RunTransactionOn(t, fixture.database, func(tx db.Transaction) {
		peaches, err := tx.GetShoppingItem(fixture.owner.ID, peachesId)
		if err != nil {
			t.Fatal(err)
		}
		if peaches.ShoppingItemState != models.ShoppingItemStateNotNeeded || peaches.UnitPriceAmount != "3.99" {
			t.Fatalf("the peaches the receipt bought: %+v", peaches)
		}
		prices, err := tx.ListShoppingItemPrices(fixture.owner.ID, peachesId)
		if err != nil || len(prices) != 1 || prices[0].StoreName != "Maple Street Market" || prices[0].FinanceReceiptID != receipts[0].ID {
			t.Fatalf("the peaches' price: %+v %v", prices, err)
		}
		toothpaste, _ := tx.GetShoppingItem(fixture.owner.ID, toothpasteId)
		if toothpaste.ShoppingItemState != models.ShoppingItemStateNeeded {
			t.Fatalf("an item for another store was checked off: %+v", toothpaste)
		}
	})
	model.mutex.Lock()
	defer model.mutex.Unlock()
	if len(model.prompts) < 2 {
		t.Fatalf("the model was asked %d times", len(model.prompts))
	}
	prompt := model.prompts[len(model.prompts)-1]
	if !strings.Contains(prompt, "PEACHES") || !strings.Contains(prompt, "Peaches") || strings.Contains(prompt, "Toothpaste") {
		t.Errorf("the match prompt shows the wrong items: %s", prompt)
	}
}

// A place is the store the person named it, else its name on the map; things
// for any store are bought only at a grocery-type shop.
func TestAPlaceIsTheStoreItIsNamed(t *testing.T) {
	t.Parallel()
	for _, each := range []struct {
		place     *models.Place
		storeName string
		isGrocery bool
	}{
		{&models.Place{PlaceName: "Example Market", OSMName: "Example Market", OSMCategory: "shop=supermarket"}, "Example Market", true},
		{&models.Place{PlaceName: "The good market", IsNamedByPerson: true, OSMName: "Example Market", OSMCategory: "shop=supermarket"}, "The good market", true},
		{&models.Place{PlaceName: "Downtown", OSMName: "Corner Pharmacy", OSMCategory: "amenity=pharmacy"}, "Corner Pharmacy", false},
		{&models.Place{PlaceName: "Somewhere"}, "Somewhere", false},
		{nil, "", false},
	} {
		storeName, isGrocery := ShoppingStoreOfPlace(each.place)
		if storeName != each.storeName || isGrocery != each.isGrocery {
			t.Errorf("%+v is %q (grocery %v), want %q (%v)", each.place, storeName, isGrocery, each.storeName, each.isGrocery)
		}
	}
}

// The arrival reminder names a few items of each list and how many more,
// and a store brand's picture is searched for under the store's name.
func TestTheArrivalReminderNamesAFewItemsOfEachList(t *testing.T) {
	t.Parallel()
	names := map[string][]string{
		"Groceries": {"Soup", "2 Apples", "Oranges", "Chili", "Bread", "Milk", "Eggs"},
		"Party":     {"Napkins"},
	}
	body := shoppingArrivalBody([]string{"Groceries", "Party"}, names, push.LanguageEnglish)
	want := "Groceries needs Soup, 2 Apples, Oranges, Chili, Bread and 2 more. Party needs Napkins."
	if body != want {
		t.Errorf("the reminder says %q, want %q", body, want)
	}
	if query := shoppingPictureQuery(&models.ShoppingItem{ItemDescription: "Soup", StoreName: "Example Market", IsStoreBrand: true}); query != "Example Market Soup" {
		t.Errorf("a store brand is searched as %q", query)
	}
	if query := shoppingPictureQuery(&models.ShoppingItem{ItemDescription: "Tomatoes"}); query != "Tomatoes grocery" {
		t.Errorf("a plain item is searched as %q", query)
	}
}

// The same notice is claimed once in its interval, and again after it.
func TestAShoppingNoticeIsClaimedOncePerInterval(t *testing.T) {
	t.Parallel()
	database, release := dbtest.AcquireDatabase(t)
	defer release()
	claim := func(key string, now time.Time) bool {
		t.Helper()
		var isClaimed bool
		if err := database.Transaction(func(tx db.Transaction) (err error) {
			isClaimed, err = claimShoppingNotice(tx, key, time.Hour, now)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return isClaimed
	}
	now := time.Now()
	if !claim("arrival one", now) {
		t.Fatal("the first notice was not claimed")
	}
	if claim("arrival one", now.Add(30*time.Minute)) {
		t.Error("the same notice was claimed again within its interval")
	}
	if !claim("arrival two", now.Add(30*time.Minute)) {
		t.Error("another notice was refused")
	}
	if !claim("arrival one", now.Add(2*time.Hour)) {
		t.Error("the notice was refused after its interval")
	}
}

// A picture found for an item is kept only when the model, shown it, says
// plainly that it is the item: a no, or an answer it did not give plainly,
// keeps no picture, since a wrong picture is worse than none.
func TestAShoppingPictureIsKeptOnlyWhenTheModelSeesTheItem(t *testing.T) {
	fixture, model := receiptJobFixture(t, `{"isMatch": true}`, `{"isMatch": false}`, `It might be the peas.`)
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, 8, 8)), nil); err != nil {
		t.Fatal(err)
	}
	item := &models.ShoppingItem{ItemDescription: "Frozen petite peas", StoreName: "Example Market"}
	page := shoppingPictureCandidate{pageTitle: "Petite peas", pageUrl: "https://shop.example.com/peas"}
	picture := &linkpreview.Image{Content: encoded.Bytes(), WidthPixels: 8, HeightPixels: 8}
	for attempt, want := range []bool{true, false, false} {
		isMatch, err := fixture.worker.isShoppingPictureOfItem(t.Context(), fixture.run(), item, page, picture, shoppingPictureOfProduct)
		if err != nil {
			t.Fatalf("attempt %d: %s", attempt, err)
		}
		if isMatch != want {
			t.Fatalf("attempt %d: isMatch %v, want %v", attempt, isMatch, want)
		}
	}
	if len(model.prompts) != 3 || !strings.Contains(model.prompts[0], "image") || !strings.Contains(model.prompts[0], "Frozen petite peas") {
		t.Fatalf("the model was not shown the picture with the item: %d prompts", len(model.prompts))
	}
}

// inventedShoppingPictureSources is a search service and a web of invented
// pages: the pages and pictures a search finds, the picture each page names,
// and the pictures that can be fetched. It records the image searches.
type inventedShoppingPictureSources struct {
	pages        []websearch.Result
	images       []websearch.ImageResult
	pagePictures map[string]string
	pictures     map[string]bool
	imageQueries []string
}

func (self *inventedShoppingPictureSources) SearchPages(ctx context.Context, query string, count int) ([]websearch.Result, error) {
	return self.pages, nil
}

func (self *inventedShoppingPictureSources) SearchImages(ctx context.Context, query string, count int) ([]websearch.ImageResult, error) {
	self.imageQueries = append(self.imageQueries, query)
	return self.images, nil
}

func (self *inventedShoppingPictureSources) PagePictureURL(ctx context.Context, pageUrl string) (string, error) {
	if pictureUrl, isThere := self.pagePictures[pageUrl]; isThere {
		return pictureUrl, nil
	}
	return "", errorprefix.New("agent: the page refused the request")
}

func (self *inventedShoppingPictureSources) FetchPicture(ctx context.Context, pictureUrl string) (*linkpreview.Image, error) {
	if !self.pictures[pictureUrl] {
		return nil, errorprefix.New("agent: no such picture")
	}
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, 8, 8)), nil); err != nil {
		return nil, err
	}
	return &linkpreview.Image{Content: encoded.Bytes(), WidthPixels: 8, HeightPixels: 8}, nil
}

// findInventedShoppingPicture adds item to a new list, runs the picture job
// for it over sources, and reads the item back.
func findInventedShoppingPicture(t *testing.T, fixture *financeFixture, item *models.ShoppingItem, sources shoppingPictureSources) *models.ShoppingItem {
	t.Helper()
	var itemId string
	dbtest.RunTransactionOn(t, fixture.database, func(tx db.Transaction) {
		dbtest.GrantPermission(t, tx, fixture.owner.ID, models.PermissionShoppingUse)
		list, err := tx.CreateShoppingList(fixture.owner.ID, "Groceries")
		if err != nil {
			t.Fatalf("CreateShoppingList: %s", err)
		}
		items, _, err := tx.AddShoppingItems(fixture.owner.ID, list.ID, []*models.ShoppingItem{item})
		if err != nil {
			t.Fatalf("AddShoppingItems: %s", err)
		}
		itemId = items[0].ID
	})
	run := fixture.run()
	run.Job = &models.AgentJob{ID: "job-picture", AgentID: fixture.agent.ID, Kind: models.AgentJobShoppingPicture, SubjectID: itemId}
	if err := fixture.worker.findShoppingPicture(t.Context(), run, sources); err != nil {
		t.Fatalf("findShoppingPicture: %s", err)
	}
	var found *models.ShoppingItem
	dbtest.RunTransactionOn(t, fixture.database, func(tx db.Transaction) {
		var err error
		if found, err = tx.GetShoppingItem(fixture.owner.ID, itemId); err != nil {
			t.Fatalf("GetShoppingItem: %s", err)
		}
	})
	return found
}

// A store's product page that refuses the server still gives the item its
// picture: the copy the search service keeps of it.
func TestAProductPictureIsTakenFromTheSearchWhenThePageRefuses(t *testing.T) {
	fixture, _ := receiptJobFixture(t, `{"resultNumber": 1, "thingName": "oat milk"}`, `{"isMatch": true}`)
	sources := &inventedShoppingPictureSources{
		pages:    []websearch.Result{{Title: "Oat milk, half gallon", URL: "https://market.example.com/oat-milk", PictureURL: "https://pictures.example.com/oat-milk.jpg"}},
		pictures: map[string]bool{"https://pictures.example.com/oat-milk.jpg": true},
	}
	found := findInventedShoppingPicture(t, fixture, &models.ShoppingItem{ItemDescription: "Oat milk", StoreName: "Example Market"}, sources)
	if found.PictureFileID == "" || found.PicturePageURL != "https://market.example.com/oat-milk" {
		t.Fatalf("the item's picture: %q from %q", found.PictureFileID, found.PicturePageURL)
	}
	if len(sources.imageQueries) != 0 {
		t.Errorf("the product's picture was kept, yet pictures of the thing were searched: %v", sources.imageQueries)
	}
}

// When no page shows the product, the item is shown a picture of the thing,
// searched by what the model said it is, without who it is for; a picture
// the model turns down is passed over.
func TestAShoppingItemGetsAPictureOfTheThingWhenNoPageShowsIt(t *testing.T) {
	fixture, model := receiptJobFixture(t, `{"resultNumber": 1, "thingName": "croissants"}`, `{"isMatch": false}`, `{"isMatch": false}`, `{"isMatch": true}`)
	sources := &inventedShoppingPictureSources{
		pages: []websearch.Result{
			{Title: "Butter croissant recipe", URL: "https://recipes.example.com/croissants", PictureURL: "https://pictures.example.com/dish.jpg"},
			{Title: "Bakery", URL: "https://bakery.example.com/"},
		},
		images: []websearch.ImageResult{
			{Title: "Croissants stock photo", PageURL: "https://stock.example.com/croissants", PictureURL: "https://stock.example.com/marked.jpg"},
			{Title: "Croissants on a board", PageURL: "https://photos.example.com/croissants", PictureURL: "https://photos.example.com/croissants.jpg"},
		},
		pictures: map[string]bool{
			"https://pictures.example.com/dish.jpg":     true,
			"https://stock.example.com/marked.jpg":      true,
			"https://photos.example.com/croissants.jpg": true,
		},
	}
	found := findInventedShoppingPicture(t, fixture, &models.ShoppingItem{ItemDescription: "Croissants for the bake sale"}, sources)
	if found.PictureFileID == "" || found.PicturePageURL != "https://photos.example.com/croissants" {
		t.Fatalf("the item's picture: %q from %q", found.PictureFileID, found.PicturePageURL)
	}
	if len(sources.imageQueries) != 1 || sources.imageQueries[0] != "croissants" {
		t.Errorf("pictures of the thing were searched as %v", sources.imageQueries)
	}
	model.mutex.Lock()
	defer model.mutex.Unlock()
	if len(model.prompts) != 4 || !strings.Contains(model.prompts[3], "need not be that product") {
		t.Fatalf("the thing's picture was not checked as a thing's: %d prompts", len(model.prompts))
	}
}

// A store's own brand is never shown another picture than its own: with no
// page showing it, it keeps no picture and is marked searched.
func TestAStoreBrandIsNotShownAPictureOfTheThing(t *testing.T) {
	fixture, _ := receiptJobFixture(t, `{"resultNumber": 1, "thingName": "olive oil"}`, `{"isMatch": false}`)
	sources := &inventedShoppingPictureSources{
		pages:    []websearch.Result{{Title: "Olive oil", URL: "https://elsewhere.example.com/olive-oil", PictureURL: "https://pictures.example.com/other-brand.jpg"}},
		images:   []websearch.ImageResult{{Title: "Olive oil", PageURL: "https://photos.example.com/olive-oil", PictureURL: "https://photos.example.com/olive-oil.jpg"}},
		pictures: map[string]bool{"https://pictures.example.com/other-brand.jpg": true, "https://photos.example.com/olive-oil.jpg": true},
	}
	found := findInventedShoppingPicture(t, fixture, &models.ShoppingItem{ItemDescription: "Olive oil", StoreName: "Example Market", IsStoreBrand: true}, sources)
	if found.PictureFileID != "" || found.PictureSearchedAt == nil {
		t.Fatalf("a store brand's picture: %q, searched %v", found.PictureFileID, found.PictureSearchedAt)
	}
	if len(sources.imageQueries) != 0 {
		t.Errorf("a store brand was searched for pictures of the thing: %v", sources.imageQueries)
	}
}
