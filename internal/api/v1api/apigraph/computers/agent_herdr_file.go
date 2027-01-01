package computers

import (
	"bytes"
	"container/list"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/ziyan/teanode/internal/agent"
	"github.com/ziyan/teanode/internal/api"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// A picture or a file of a coding session's turns, for the person to look
// at where they follow the session: read from the computer the session is
// on when it is asked for, served the way a file of a conversation is (a
// picture, a video or a sound as itself, a PDF in the browser's viewer, text
// as its words), and kept nowhere but a few minutes in memory. A player asks
// for a video a range at a time, and each range would otherwise read the
// whole file from the computer again.

// The bounds of what is kept.
const (
	// herdrFilesKeptFor is how long a picture the history holds is kept,
	// and herdrDiskFilesKeptFor a file on disk, which the session may write
	// again.
	herdrFilesKeptFor     = 3 * time.Minute
	herdrDiskFilesKeptFor = 30 * time.Second
	herdrFilesKeptBytes   = 192 << 20
)

// herdrFileKept is one file read, kept for the requests that follow.
type herdrFileKept struct {
	key    string
	file   *agent.HerdrFile
	readAt time.Time
}

// herdrFilesKept are the files read last, the newest at the front.
type herdrFilesKept struct {
	mutex     sync.Mutex
	files     *list.List
	byKey     map[string]*list.Element
	byteCount int
}

var keptHerdrFiles = &herdrFilesKept{files: list.New(), byKey: map[string]*list.Element{}}

func (self *herdrFilesKept) get(key string, now time.Time) *agent.HerdrFile {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	element := self.byKey[key]
	if element == nil {
		return nil
	}
	kept := element.Value.(*herdrFileKept)
	keptFor := herdrDiskFilesKeptFor
	if kept.file.IsUnchanging {
		keptFor = herdrFilesKeptFor
	}
	if now.Sub(kept.readAt) > keptFor {
		self.removeLocked(element)
		return nil
	}
	return kept.file
}

func (self *herdrFilesKept) put(key string, file *agent.HerdrFile, now time.Time) {
	size := len(file.FileContent)
	if size > herdrFilesKeptBytes/2 {
		return
	}
	self.mutex.Lock()
	defer self.mutex.Unlock()
	if element := self.byKey[key]; element != nil {
		self.removeLocked(element)
	}
	self.byKey[key] = self.files.PushFront(&herdrFileKept{key: key, file: file, readAt: now})
	self.byteCount += size
	for self.byteCount > herdrFilesKeptBytes {
		self.removeLocked(self.files.Back())
	}
}

func (self *herdrFilesKept) removeLocked(element *list.Element) {
	kept := element.Value.(*herdrFileKept)
	self.files.Remove(element)
	delete(self.byKey, kept.key)
	self.byteCount -= len(kept.file.FileContent)
}

func (self *ComputersResolver) agentHerdrFileView(response http.ResponseWriter, request *http.Request) {
	_, found, ok := self.AgentAttachmentPersonFor(response, request, false)
	if !ok {
		return
	}
	worker := self.AgentWorker()
	if worker == nil {
		self.WriteJSON(response, http.StatusServiceUnavailable, map[string]string{"error": errorprefix.ForPerson(agent.ErrUnavailable)})
		return
	}
	query := request.URL.Query()
	computerName, paneId, reference := query.Get("computer"), query.Get("paneId"), query.Get("reference")
	isThumbnail := query.Get("thumbnail") == "1"
	if paneId == "" || reference == "" {
		self.WriteJSON(response, http.StatusBadRequest, map[string]string{"error": "name the pane and the file"})
		return
	}
	key := fmt.Sprintf("%s\x00%s\x00%s\x00%s\x00%t", found.ID, computerName, paneId, reference, isThumbnail)
	now := time.Now()
	file := keptHerdrFiles.get(key, now)
	if file == nil {
		read, err := worker.ReadHerdrFile(request.Context(), found.ID, computerName, paneId, reference, isThumbnail)
		if err != nil {
			self.WriteJSON(response, http.StatusNotFound, map[string]string{"error": errorprefix.ForPerson(err)})
			return
		}
		file = read
		keptHerdrFiles.put(key, file, now)
	}
	view := api.ViewOfContent(file.FileName, file.FileContentType, file.FileContent)
	response.Header().Set("Content-Type", view.ContentType)
	response.Header().Set("Content-Disposition", fmt.Sprintf("%s; filename=%q", view.Disposition, file.FileName))
	response.Header().Set("Content-Security-Policy", view.ContentSecurityPolicy)
	response.Header().Set("X-Content-Type-Options", "nosniff")
	if file.IsUnchanging {
		// A picture the history holds is the same picture under the same
		// reference for as long as the history keeps it.
		response.Header().Set("Cache-Control", "private, max-age=86400")
	} else {
		response.Header().Set("Cache-Control", "private, no-cache")
	}
	http.ServeContent(response, request, "", time.Time{}, bytes.NewReader(file.FileContent))
}
