package organizer

import "testing"

// Two spellings of a store are searched for as spelled, so they are kept
// apart; the typographic apostrophe is the one difference the search does
// not keep, since it is made plain before the provider is asked.
func TestWatchedStoreSearchesAreKeptByTheWordsSearched(t *testing.T) {
	t.Parallel()
	cacheKey := func(storeName string) string { return watchedStoreCacheKey(storeName, 40.0, -75.0) }
	if cacheKey("Example Market") == cacheKey("Example-Market") {
		t.Error("two spellings share one cached answer")
	}
	if cacheKey("Example Market") == cacheKey("Examplemarket") {
		t.Error("two spellings share one cached answer")
	}
	if cacheKey("Joe’s Market") != cacheKey("Joe's Market") {
		t.Error("a typographic apostrophe is searched for as a plain one")
	}
	if cacheKey("Example Market") == watchedStoreCacheKey("Example Market", 40.1, -75.0) {
		t.Error("two cells share one cached answer")
	}
}
