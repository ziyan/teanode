package photos

import (
	"strings"
	"testing"
	"time"

	"github.com/ziyan/teanode/internal/db"
)

// The words of a search are read as a vector once for the listing and the
// count a page asks for together, and read again for other words, for another
// account, and after a few seconds.
func TestTheReadingOfASearchIsKeptForAFewSeconds(test *testing.T) {
	test.Parallel()
	var cache photoSearchMeaningCache
	calls := 0
	embed := func() *db.PhotoSearchMeaning {
		calls++
		return &db.PhotoSearchMeaning{ModelName: "test-model", Vector: []float32{1}}
	}
	first := cache.read("user-one", "harbor", embed)
	if again := cache.read("user-one", "harbor", embed); again != first || calls != 1 {
		test.Fatalf("the listing and the count read the words %d times", calls)
	}
	cache.read("user-one", "market", embed)
	cache.read("user-two", "harbor", embed)
	if calls != 3 {
		test.Fatalf("other words and another account share a reading: %d", calls)
	}
	// An answer of nothing is kept too, so a model that does not answer is not
	// asked again for each request of the page.
	nothing := func() *db.PhotoSearchMeaning { calls++; return nil }
	cache.read("user-one", "silence", nothing)
	cache.read("user-one", "silence", nothing)
	if calls != 4 {
		test.Fatalf("a missing answer was asked for again: %d", calls)
	}
	// After the lifetime it is read again.
	func() {
		cache.mutex.Lock()
		defer cache.mutex.Unlock()
		for key, entry := range cache.entries {
			entry.expiresAt = time.Now().Add(-time.Second)
			cache.entries[key] = entry
		}
	}()
	cache.read("user-one", "harbor", embed)
	if calls != 5 {
		test.Fatalf("an old reading was kept: %d", calls)
	}
	// And it never holds more than its limit.
	for index := range 2 * photoSearchMeaningLimit {
		cache.read("user-one", strings.Repeat("w", index+1), embed)
	}
	var kept int
	func() {
		cache.mutex.Lock()
		defer cache.mutex.Unlock()
		kept = len(cache.entries)
	}()
	if kept > photoSearchMeaningLimit {
		test.Fatalf("%d readings are kept", kept)
	}
}
