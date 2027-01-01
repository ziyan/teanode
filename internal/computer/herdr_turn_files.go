package computer

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/ziyan/teanode/internal/picture"
)

// The pictures and files of a coding session's turns.
//
// A session looks at pictures (a screenshot a tool answered with, one the
// person pasted) and reads, writes and makes files (a PDF a script wrote, a
// chart). A read of the session says which, with each one's name, type and
// size, so that the person can see them where they follow the session; the
// bytes stay here until one is looked at, because most never are.
//
// A picture is held in the history file itself, base64 in the line that
// holds it. It is referred to by where that line begins, a hash of the line
// and its number among the line's pictures, and reading it reads that one
// line again. A file on disk is one the session named: a path a tool was
// given, or a path to a document, a picture, a video or a sound in what was
// said or answered. It is referred to by its path and the line that named
// it, and reading it checks that the line still names it, so that a
// reference reads only what the session itself named.

// FeatureHerdrTurnFiles is the files of a read's turns and the herdr_file
// action that reads one. A program that predates it lists none.
const FeatureHerdrTurnFiles = "herdr_turn_files"

// The bounds of the files of turns.
const (
	// herdrTurnFilesMost is how many files one turn lists.
	herdrTurnFilesMost = 8
	// herdrTurnFileMostBytes is the largest file on disk that is listed and
	// read.
	herdrTurnFileMostBytes = 64 << 20
	// herdrThumbnailPixels is the longest side of a preview.
	herdrThumbnailPixels = 480
	// herdrTextScanBytes is how much of a text is looked through for the
	// paths it names: a tool's answer can run to megabytes.
	herdrTextScanBytes = 256 << 10
	// herdrLineMostBytes is the longest history line read back for a
	// picture: a line holds a message, and a message a few pictures.
	herdrLineMostBytes = 128 << 20
)

// HerdrTurnFile is a picture a turn holds or a file it names, as a read
// gives it: what it is, never its bytes.
type HerdrTurnFile struct {
	// HerdrFileReference is what herdr_file is asked with to read it.
	HerdrFileReference string     `json:"herdrFileReference"`
	FileName           string     `json:"fileName"`
	FileContentType    string     `json:"fileContentType"`
	FileByteCount      int64      `json:"fileByteCount"`
	FileCreatedAt      *time.Time `json:"fileCreatedAt,omitempty"`
	FileModifiedAt     *time.Time `json:"fileModifiedAt,omitempty"`
	// FilePath is where a file on disk is on this computer; empty for a
	// picture held in the history.
	FilePath string `json:"filePath,omitempty"`
	// HasThumbnail says a small picture of it can be asked for.
	HasThumbnail bool `json:"hasThumbnail,omitempty"`
}

// HerdrFileResult is a picture or a file of a turn, bytes and all, or its
// preview.
type HerdrFileResult struct {
	FileName        string `json:"fileName"`
	FileContentType string `json:"fileContentType"`
	FileByteCount   int64  `json:"fileByteCount"`
	FileContent     []byte `json:"fileContent"`
	// IsUnchanging says the same reference always reads the same bytes: a
	// picture held in the history. A file on disk may be written again.
	IsUnchanging bool `json:"isUnchanging,omitempty"`
}

// turnPicture is a picture a history line holds.
type turnPicture struct {
	// pictureNumber is its place among the line's pictures, from 1.
	pictureNumber int
	mediaType     string
	base64Text    string
	lineOffset    int64
	lineHash      string
}

// turnPath is a path a history line names.
type turnPath struct {
	pathText string
	// isNamedByTool says a tool was given it, as the file to read or
	// write, rather than its being named in words.
	isNamedByTool bool
	// directory is the directory the line says the session was in, which a
	// relative path is in; empty when the line does not say.
	directory  string
	lineOffset int64
	lineHash   string
}

// The kinds of reference.
const (
	herdrReferenceKindHistory = "history"
	herdrReferenceKindDisk    = "disk"
	herdrReferenceKindSent    = "sent"
)

// herdrFileReference is what a reference says, encoded as base64 JSON so
// that every surface passes it on as it is.
type herdrFileReference struct {
	ReferenceKind string `json:"referenceKind"`
	LineOffset    int64  `json:"lineOffset,omitempty"`
	LineHash      string `json:"lineHash,omitempty"`
	PictureNumber int    `json:"pictureNumber,omitempty"`
	FilePath      string `json:"filePath,omitempty"`
}

func (self *herdrFileReference) encoded() string {
	data, _ := json.Marshal(self)
	return base64.RawURLEncoding.EncodeToString(data)
}

func decodeHerdrFileReference(text string) (*herdrFileReference, error) {
	data, err := base64.RawURLEncoding.DecodeString(strings.TrimSpace(text))
	if err != nil {
		return nil, errors.New("computer: the file reference is not one a read gave")
	}
	var reference herdrFileReference
	if err := json.Unmarshal(data, &reference); err != nil {
		return nil, errors.New("computer: the file reference is not one a read gave")
	}
	return &reference, nil
}

// withPaths puts the paths a line names on the turns made of it.
func withPaths(turns []*HerdrTurn, paths []*turnPath) []*HerdrTurn {
	if len(turns) > 0 && len(paths) > 0 {
		turns[len(turns)-1].paths = append(turns[len(turns)-1].paths, paths...)
	}
	return turns
}

// withPictures puts the pictures a line holds on the turns made of it.
func withPictures(turns []*HerdrTurn, pictures []*turnPicture) []*HerdrTurn {
	if len(turns) > 0 && len(pictures) > 0 {
		turns[len(turns)-1].pictures = append(turns[len(turns)-1].pictures, pictures...)
	}
	return turns
}

// placeLine says where in the history the line the turns were made of
// begins, for the pictures and paths they hold, and hashes it so that a
// reference to it is not read from another line.
func placeLine(turns []*HerdrTurn, line []byte, lineOffset int64) {
	lineHash := ""
	for _, turn := range turns {
		if len(turn.pictures) == 0 && len(turn.paths) == 0 {
			continue
		}
		if lineHash == "" {
			lineHash = hashOfLine(line)
		}
		for _, picture := range turn.pictures {
			picture.lineOffset, picture.lineHash = lineOffset, lineHash
		}
		for _, path := range turn.paths {
			path.lineOffset, path.lineHash = lineOffset, lineHash
		}
	}
}

// decodedByteCount is how many bytes base64 text decodes to, without
// decoding it.
func decodedByteCount(base64Text string) int64 {
	padding := len(base64Text) - len(strings.TrimRight(base64Text, "="))
	return int64(len(base64Text)/4*3 - padding)
}

func hashOfLine(line []byte) string {
	sum := sha256.Sum256(line)
	return hex.EncodeToString(sum[:8])
}

// The endings of the files named in words that are listed: what a person
// would open from a session (a document it wrote, a picture, a video, a
// sound), not every source file a session mentions.
var namedInWordsTypes = map[string]string{
	".pdf": "application/pdf", ".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg",
	".gif": "image/gif", ".webp": "image/webp", ".mp4": "video/mp4", ".mov": "video/quicktime",
	".m4v": "video/x-m4v", ".webm": "video/webm", ".mp3": "audio/mpeg", ".m4a": "audio/mp4",
	".wav": "audio/wav", ".aac": "audio/aac", ".ogg": "audio/ogg", ".flac": "audio/flac",
}

// The endings of the further files listed when a tool was given them:
// documents a person reads as text.
var namedByToolTypes = map[string]string{
	".md": "text/markdown", ".txt": "text/plain", ".csv": "text/csv", ".tsv": "text/tab-separated-values",
	".log": "text/plain", ".json": "application/json", ".yaml": "application/yaml", ".yml": "application/yaml",
}

// contentTypeOfPath is the type of a file listed by its ending, or empty
// for one that is not listed.
func contentTypeOfPath(path string, isNamedByTool bool) string {
	ending := strings.ToLower(filepath.Ext(path))
	if contentType := namedInWordsTypes[ending]; contentType != "" {
		return contentType
	}
	if isNamedByTool {
		return namedByToolTypes[ending]
	}
	return ""
}

// namedInText are the paths of files a text names that a person would open.
// A word is split off at spaces, quotes, brackets and the like; an address
// (anything with "://") is not a path.
func namedInText(text, directory string) []*turnPath {
	if len(text) > herdrTextScanBytes {
		text = text[:herdrTextScanBytes]
	}
	var paths []*turnPath
	for _, word := range strings.FieldsFunc(text, isPathBoundary) {
		word = strings.TrimLeft(strings.TrimRight(word, ".,:;!?"), "@")
		if word == "" || strings.Contains(word, "://") || contentTypeOfPath(word, false) == "" {
			continue
		}
		paths = append(paths, &turnPath{pathText: word, directory: directory})
	}
	return paths
}

func isPathBoundary(character rune) bool {
	switch character {
	case ' ', '\t', '\n', '\r', '"', '\'', '`', '(', ')', '[', ']', '{', '}', '<', '>', '|', ';', '=', ',', '*':
		return true
	}
	return false
}

// namedByTool are the paths a tool's input gives it as the file to read or
// write, and the paths its command names in words.
func namedByTool(input json.RawMessage, directory string) []*turnPath {
	var fields map[string]any
	if json.Unmarshal(input, &fields) != nil {
		return nil
	}
	var paths []*turnPath
	for _, name := range []string{"file_path", "path", "notebook_path", "Path", "target_file"} {
		if value, ok := fields[name].(string); ok && strings.TrimSpace(value) != "" {
			paths = append(paths, &turnPath{pathText: strings.TrimSpace(value), isNamedByTool: true, directory: directory})
		}
	}
	for _, name := range []string{"command", "cmd", "CommandLine"} {
		switch value := fields[name].(type) {
		case string:
			paths = append(paths, namedInText(value, directory)...)
		case []any:
			for _, part := range value {
				if text, ok := part.(string); ok {
					paths = append(paths, namedInText(text, directory)...)
				}
			}
		}
	}
	return paths
}

// The folders whose files are never listed or read, wherever they are: they
// hold keys.
var herdrPrivateFolders = map[string]bool{".ssh": true, ".gnupg": true, ".aws": true, ".secrets": true, ".password-store": true}

// resolvePath is where a path a session named is: under the home directory
// for "~/", in the line's directory (else the session's) for a relative one.
func resolvePath(pathText, directory, sessionDirectory, home string) string {
	switch {
	case strings.HasPrefix(pathText, "~/"):
		pathText = filepath.Join(home, pathText[2:])
	case !filepath.IsAbs(pathText):
		if directory == "" {
			directory = sessionDirectory
		}
		if directory == "" {
			return ""
		}
		pathText = filepath.Join(directory, pathText)
	}
	return filepath.Clean(pathText)
}

// isPrivatePath says whether a path goes through a folder that holds keys.
func isPrivatePath(path string) bool {
	for _, part := range strings.Split(filepath.ToSlash(path), "/") {
		if herdrPrivateFolders[part] {
			return true
		}
	}
	return false
}

// diskFileAt is the file at a path as one to list: a regular file, there
// now, not too large and in no folder that holds keys; nil otherwise. The
// path is followed through links, and where it leads is held to the same.
func diskFileAt(path string) (os.FileInfo, error) {
	if path == "" || isPrivatePath(path) {
		return nil, errors.New("computer: not a file that is shown")
	}
	real, err := filepath.EvalSymlinks(path)
	if err != nil {
		return nil, err
	}
	if isPrivatePath(real) {
		return nil, errors.New("computer: not a file that is shown")
	}
	info, err := os.Stat(real)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() == 0 {
		return nil, errors.New("computer: not a file")
	}
	if info.Size() > herdrTurnFileMostBytes {
		return nil, fmt.Errorf("computer: the file is %d MB, more than the %d MB shown", info.Size()>>20, herdrTurnFileMostBytes>>20)
	}
	return info, nil
}

// placeTurnFiles gives each turn its files: the pictures it holds, then the
// files on disk it names that are there now, a picture file left out of a
// turn that holds a picture already (it is the picture the tool answered
// with).
func (self *Herdr) placeTurnFiles(session *HerdrSession, turns []*HerdrTurn) {
	for _, turn := range turns {
		files := turn.TurnFiles
		for _, held := range turn.pictures {
			if len(files) >= herdrTurnFilesMost {
				break
			}
			ending := ".png"
			if endings, _ := mime.ExtensionsByType(held.mediaType); len(endings) > 0 {
				ending = endings[0]
			}
			if held.mediaType == "image/jpeg" {
				ending = ".jpg"
			}
			reference := &herdrFileReference{ReferenceKind: herdrReferenceKindHistory, LineOffset: held.lineOffset, LineHash: held.lineHash, PictureNumber: held.pictureNumber}
			files = append(files, &HerdrTurnFile{
				HerdrFileReference: reference.encoded(), FileName: fmt.Sprintf("picture-%d%s", len(files)+1, ending),
				FileContentType: held.mediaType, FileByteCount: decodedByteCount(held.base64Text),
				HasThumbnail: picture.IsDecodable(held.mediaType),
			})
		}
		isPictureHeld := len(turn.pictures) > 0
		seen := map[string]bool{}
		for _, named := range turn.paths {
			if len(files) >= herdrTurnFilesMost {
				break
			}
			contentType := contentTypeOfPath(named.pathText, named.isNamedByTool)
			if contentType == "" || (isPictureHeld && strings.HasPrefix(contentType, "image/")) {
				continue
			}
			path := resolvePath(named.pathText, named.directory, session.WorkingDirectory, self.home)
			if path == "" || seen[path] {
				continue
			}
			seen[path] = true
			info, err := diskFileAt(path)
			if err != nil {
				continue
			}
			modifiedAt := info.ModTime()
			reference := &herdrFileReference{ReferenceKind: herdrReferenceKindDisk, LineOffset: named.lineOffset, LineHash: named.lineHash, FilePath: path}
			files = append(files, &HerdrTurnFile{
				HerdrFileReference: reference.encoded(), FileName: filepath.Base(path), FileContentType: contentType,
				FileByteCount: info.Size(), FilePath: path, HasThumbnail: picture.IsDecodable(contentType),
				FileCreatedAt: fileCreationTime(path, info), FileModifiedAt: &modifiedAt,
			})
		}
		turn.TurnFiles = files
	}
}

// file reads one picture or file of a session's turns, or its preview.
func (self *Herdr) file(ctx context.Context, arguments *HerdrArguments) (*HerdrFileResult, error) {
	reference, err := decodeHerdrFileReference(arguments.HerdrFileReference)
	if err != nil {
		return nil, err
	}
	session, err := self.session(ctx, arguments.PaneID)
	if err != nil {
		return nil, err
	}
	var result *HerdrFileResult
	switch reference.ReferenceKind {
	case herdrReferenceKindHistory:
		result, err = self.historyPicture(session, reference)
	case herdrReferenceKindDisk:
		result, err = self.namedFile(session, reference)
	case herdrReferenceKindSent:
		result, err = self.sentFile(reference)
	default:
		err = errors.New("computer: the file reference is not one a read gave")
	}
	if err != nil {
		return nil, err
	}
	if arguments.IsThumbnail {
		return thumbnailOf(result)
	}
	return result, nil
}

// errHistoryMoved is a reference to a line the history no longer has where
// it was.
var errHistoryMoved = errors.New("computer: the session's history has changed since it was read; read it again")

// historyLine is the line of a session's history a reference names, after
// its hash is checked.
func historyLine(session *HerdrSession, reference *herdrFileReference) ([]byte, error) {
	if session.TranscriptPath == "" || reference.LineOffset < 0 {
		return nil, errHistoryMoved
	}
	file, err := os.Open(session.TranscriptPath)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	if _, err := file.Seek(reference.LineOffset, io.SeekStart); err != nil {
		return nil, errHistoryMoved
	}
	reader := bufio.NewReaderSize(io.LimitReader(file, herdrLineMostBytes), 1<<20)
	line, err := reader.ReadBytes('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	line = bytesTrimNewline(line)
	if hashOfLine(line) != reference.LineHash {
		return nil, errHistoryMoved
	}
	return line, nil
}

func bytesTrimNewline(line []byte) []byte {
	if len(line) > 0 && line[len(line)-1] == '\n' {
		return line[:len(line)-1]
	}
	return line
}

// historyPicture is a picture held in a session's history.
func (self *Herdr) historyPicture(session *HerdrSession, reference *herdrFileReference) (*HerdrFileResult, error) {
	line, err := historyLine(session, reference)
	if err != nil {
		return nil, err
	}
	for _, turn := range turnsOfLine(session.CodingAgentKind, line) {
		for _, held := range turn.pictures {
			if held.pictureNumber != reference.PictureNumber {
				continue
			}
			content, err := base64.StdEncoding.DecodeString(held.base64Text)
			if err != nil {
				return nil, errors.New("computer: the picture in the session's history could not be read")
			}
			return &HerdrFileResult{
				FileName: fmt.Sprintf("picture-%d", held.pictureNumber), FileContentType: held.mediaType,
				FileByteCount: int64(len(content)), FileContent: content, IsUnchanging: true,
			}, nil
		}
	}
	return nil, errHistoryMoved
}

// namedFile is a file on disk a line of a session's history names, read
// only when that line names it still.
func (self *Herdr) namedFile(session *HerdrSession, reference *herdrFileReference) (*HerdrFileResult, error) {
	line, err := historyLine(session, reference)
	if err != nil {
		return nil, err
	}
	contentType := ""
	for _, turn := range turnsOfLine(session.CodingAgentKind, line) {
		for _, named := range turn.paths {
			if resolvePath(named.pathText, named.directory, session.WorkingDirectory, self.home) == reference.FilePath {
				contentType = contentTypeOfPath(named.pathText, named.isNamedByTool)
			}
		}
	}
	if contentType == "" {
		return nil, errors.New("computer: the session does not name that file")
	}
	return readDiskFile(reference.FilePath, contentType)
}

// sentFile is a file sent with a prompt through TeaNode, which a queued
// prompt shows: only one in the folder sent files are written to.
func (self *Herdr) sentFile(reference *herdrFileReference) (*HerdrFileResult, error) {
	root := filepath.Join(self.home, herdrSentFilesPath)
	relative, err := filepath.Rel(root, filepath.Clean(reference.FilePath))
	if err != nil || relative == "." || strings.HasPrefix(relative, "..") {
		return nil, errors.New("computer: not a file sent to the session")
	}
	if info, err := os.Lstat(reference.FilePath); err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("computer: the file sent to the session is gone")
	}
	contentType := contentTypeOfPath(reference.FilePath, true)
	if contentType == "" {
		contentType = mime.TypeByExtension(filepath.Ext(reference.FilePath))
	}
	return readDiskFile(reference.FilePath, contentType)
}

func readDiskFile(path, contentType string) (*HerdrFileResult, error) {
	if _, err := diskFileAt(path); err != nil {
		return nil, fmt.Errorf("computer: %s cannot be read: %w", filepath.Base(path), err)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("computer: %s cannot be read: %w", filepath.Base(path), err)
	}
	if contentType == "" {
		contentType = "application/octet-stream"
	}
	return &HerdrFileResult{FileName: filepath.Base(path), FileContentType: contentType, FileByteCount: int64(len(content)), FileContent: content}, nil
}

// thumbnailOf is a picture made small: a JPEG no longer than
// herdrThumbnailPixels on its longer side.
func thumbnailOf(result *HerdrFileResult) (*HerdrFileResult, error) {
	if !picture.IsDecodable(result.FileContentType) {
		return nil, errors.New("computer: there is no preview of a file that is not a picture")
	}
	decoded, err := picture.Decode(result.FileContent)
	if err != nil {
		return nil, err
	}
	content, err := picture.EncodeJPEG(picture.Scale(decoded, herdrThumbnailPixels), 80)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSuffix(result.FileName, filepath.Ext(result.FileName)) + ".jpg"
	return &HerdrFileResult{FileName: name, FileContentType: "image/jpeg", FileByteCount: int64(len(content)), FileContent: content, IsUnchanging: result.IsUnchanging}, nil
}

// Prompts typed through TeaNode that a session's history does not hold yet.
//
// A session at work takes a prompt at its next step, and writes it to its
// history only then, so a read straight after a send would show nothing of
// it. The program remembers what it typed, by pane, and a read of the newest
// turns gives each one still waiting as a queued turn of the person's.
const (
	// herdrSentSlack is how long before a prompt was typed a turn of the
	// history may say it was, the two clocks being read apart.
	herdrSentSlack = 5 * time.Second
	// herdrSentIdleGone is how long a prompt is shown once the session sits
	// idle: an idle session takes a prompt at once, so one still waiting
	// then was never taken.
	herdrSentIdleGone = 2 * time.Minute
	// herdrSentKept is the longest a prompt is shown.
	herdrSentKept = 30 * time.Minute
	// herdrSentMost bounds what is kept for a pane.
	herdrSentMost = 20
)

// herdrSentPrompt is a prompt typed through TeaNode.
type herdrSentPrompt struct {
	// wordsText is what the person wrote, without the paths of the files
	// typed before it.
	wordsText string
	filePaths []string
	sentAt    time.Time
	// codingSessionId is the session the pane ran when it was typed: a
	// prompt typed into a session since restarted or left is not waiting.
	codingSessionId string
	// transcriptBeforeSend bounds the history that can contain this prompt.
	transcriptBeforeSend os.FileInfo
}

// rememberSent keeps a prompt just typed into a pane. A slash command is
// not kept: the coding agent takes it itself, and it never becomes a turn
// of the person's to wait for.
func (self *Herdr) rememberSent(paneId, codingSessionId, wordsText string, filePaths []string, sentAt time.Time, transcriptBeforeSend os.FileInfo) {
	wordsText = strings.TrimSpace(wordsText)
	if len(filePaths) == 0 && isSlashCommand(wordsText) {
		return
	}
	self.mutex.Lock()
	defer self.mutex.Unlock()
	// Sends to one pane can reach here out of order, each having captured
	// its send time before typing: keep the list ordered by that time, which
	// the first-taken reset relies on.
	kept := append(self.sentPrompts[paneId], nil)
	position := len(kept) - 1
	for position > 0 && kept[position-1].sentAt.After(sentAt) {
		kept[position] = kept[position-1]
		position--
	}
	kept[position] = &herdrSentPrompt{
		wordsText: wordsText, filePaths: filePaths, sentAt: sentAt, codingSessionId: codingSessionId, transcriptBeforeSend: transcriptBeforeSend,
	}
	if len(kept) > herdrSentMost {
		kept = kept[len(kept)-herdrSentMost:]
	}
	self.sentPrompts[paneId] = kept
}

// isSlashCommand is whether text is a slash command such as "/compact" or
// "/model name": its first word is a slash and a name, and is not a path that
// exists on this computer, so a prompt that opens with a path is ordinary text.
func isSlashCommand(text string) bool {
	fields := strings.Fields(text)
	if len(fields) == 0 || !slashCommandPattern.MatchString(fields[0]) {
		return false
	}
	_, err := os.Stat(fields[0])
	return err != nil
}

var slashCommandPattern = regexp.MustCompile(`^/[A-Za-z][A-Za-z0-9_:-]*$`)

func (self *herdrSentPrompt) isExpired(session *HerdrSession, now time.Time) bool {
	age := now.Sub(self.sentAt)
	return age > herdrSentKept || (session.HerdrSessionState == HerdrSessionStateIdle && age > herdrSentIdleGone)
}

func (self *herdrSentPrompt) isForSession(session *HerdrSession) bool {
	return self.codingSessionId == "" || session.CodingSessionID == "" || self.codingSessionId == session.CodingSessionID
}

// firstPendingPromptFile returns the earliest file position where an
// outstanding prompt could have been recorded. A missing position or a
// change of file calls for reading from the start.
func (self *Herdr) firstPendingPromptFile(session *HerdrSession, now time.Time) (os.FileInfo, bool) {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	var firstSend os.FileInfo
	for _, prompt := range self.sentPrompts[session.PaneID] {
		if prompt.isExpired(session, now) || !prompt.isForSession(session) {
			continue
		}
		beforeSend := prompt.transcriptBeforeSend
		if beforeSend == nil || (firstSend != nil && !os.SameFile(firstSend, beforeSend)) {
			return nil, true
		}
		if firstSend == nil || beforeSend.Size() < firstSend.Size() {
			firstSend = beforeSend
		}
	}
	return firstSend, firstSend != nil
}

// queuedTurns are the prompts typed into a session that the turns read do
// not hold yet, as turns of the person's, oldest first. A prompt is
// forgotten once a turn of the person's holds its words (any turn of the
// person's, for files sent alone), once a prompt typed after it has been
// taken (a session takes what waits in order, so what was typed before was
// taken as something else, such as the answer to a form or a key), once the
// pane runs another session than the one it was typed into, once the
// session has sat idle a while after it, or once it is old.
func (self *Herdr) queuedTurns(session *HerdrSession, turns []*HerdrTurn, now time.Time) []*HerdrTurn {
	self.mutex.Lock()
	defer self.mutex.Unlock()
	sent := self.sentPrompts[session.PaneID]
	if len(sent) == 0 {
		return nil
	}
	isTaken := make([]bool, len(turns))
	var waiting []*herdrSentPrompt
	// otherSessions are the prompts of another session of the pane than the
	// one this read saw: a read may hold an older view of the pane than a
	// send that just ran, so they are left as they are, neither shown nor
	// forgotten. They age out like the rest.
	var otherSessions []*herdrSentPrompt
	for _, prompt := range sent {
		if prompt.isExpired(session, now) {
			continue
		}
		if !prompt.isForSession(session) {
			otherSessions = append(otherSessions, prompt)
			continue
		}
		if takenAt, isOwnTurn := takingTurn(prompt, turns, isTaken); takenAt >= 0 {
			isTaken[takenAt] = true
			// What was typed before it is not waiting any more, when the
			// turn is this prompt's own and not one that was there already.
			if isOwnTurn {
				waiting = nil
			}
			continue
		}
		waiting = append(waiting, prompt)
	}
	kept := otherSessions
	var queued []*HerdrTurn
	for _, prompt := range waiting {
		kept = append(kept, prompt)
		sentAt := prompt.sentAt
		turn := &HerdrTurn{HerdrTurnRole: HerdrTurnRolePerson, TurnText: prompt.wordsText, TurnAt: &sentAt, IsQueued: true}
		for _, path := range prompt.filePaths {
			reference := &herdrFileReference{ReferenceKind: herdrReferenceKindSent, FilePath: path}
			contentType := contentTypeOfPath(path, true)
			if contentType == "" {
				contentType = mime.TypeByExtension(filepath.Ext(path))
			}
			var byteCount int64
			if info, err := os.Stat(path); err == nil {
				byteCount = info.Size()
			}
			turn.TurnFiles = append(turn.TurnFiles, &HerdrTurnFile{
				HerdrFileReference: reference.encoded(), FileName: filepath.Base(path), FileContentType: contentType,
				FileByteCount: byteCount, FilePath: path, HasThumbnail: picture.IsDecodable(contentType),
			})
		}
		queued = append(queued, turn)
	}
	// The list stays ordered by sentAt, which the first-taken reset relies on.
	sort.SliceStable(kept, func(first, second int) bool { return kept[first].sentAt.Before(kept[second].sentAt) })
	if len(kept) == 0 {
		delete(self.sentPrompts, session.PaneID)
	} else {
		self.sentPrompts[session.PaneID] = kept
	}
	return queued
}

// takingTurn is the index of the turn of the person's that took a prompt,
// or -1. isOwnTurn says the turn is surely this prompt's: it holds its words,
// or it began after the prompt was typed. Files sent alone match any turn in
// the grace window, which may be one that was there before.
func takingTurn(prompt *herdrSentPrompt, turns []*HerdrTurn, isTaken []bool) (int, bool) {
	words := strings.Join(strings.Fields(prompt.wordsText), " ")
	for index, turn := range turns {
		if isTaken[index] || turn.HerdrTurnRole != HerdrTurnRolePerson || turn.IsQueued {
			continue
		}
		if turn.TurnAt != nil && turn.TurnAt.Before(prompt.sentAt.Add(-herdrSentSlack)) {
			continue
		}
		if words != "" && strings.Contains(strings.Join(strings.Fields(turn.TurnText), " "), words) {
			return index, turn.TurnAt == nil || !turn.TurnAt.Before(prompt.sentAt)
		}
		if words == "" {
			return index, turn.TurnAt != nil && !turn.TurnAt.Before(prompt.sentAt)
		}
	}
	return -1, false
}
