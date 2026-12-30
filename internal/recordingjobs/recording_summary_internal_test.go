package recordingjobs

import (
	"strings"
	"testing"
)

func TestSplitRecordingPiecesKeepsEveryCharacter(test *testing.T) {
	test.Parallel()
	long := strings.Repeat("x", 25)
	pieces := splitRecordingPieces([]string{"short", long, "tail"}, 10)
	if joined := strings.ReplaceAll(strings.Join(pieces, ""), "\n", ""); joined != "short"+long+"tail" {
		test.Fatalf("pieces lost or reordered text: %q", pieces)
	}
	for _, piece := range pieces {
		if len([]rune(piece)) > 11 {
			test.Fatalf("a piece is over the bound: %q", piece)
		}
	}
}
