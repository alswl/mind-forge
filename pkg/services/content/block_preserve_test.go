package content

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestBlockRewritesPreserveOtherEntries(t *testing.T) {
	for _, operation := range []string{"new", "move", "renumber"} {
		t.Run(operation, func(t *testing.T) {
			root := t.TempDir()
			putContent(t, root, "docs/post/01-title.md", "# Title\n")
			putContent(t, root, "docs/post/09-last.md", "last\n")
			putContent(t, root, "docs/post/media/sample.txt", "attachment\n")
			putContent(t, root, "docs/post/.hidden.md", "hidden\n")
			attachment := filepath.Join(root, "docs/post/media/sample.txt")
			if err := os.Chmod(attachment, 0o600); err != nil {
				t.Fatal(err)
			}
			original, err := os.Stat(attachment)
			if err != nil {
				t.Fatal(err)
			}
			link := filepath.Join(root, "docs/post/03-link.md")
			if err := os.Symlink("missing-target", link); err != nil {
				t.Fatal(err)
			}
			if err := os.Mkdir(filepath.Join(root, "docs/post/folder.md"), 0o750); err != nil {
				t.Fatal(err)
			}
			for _, dry := range []bool{true, false} {
				switch operation {
				case "new":
					_, err = NewBlock(root, "docs/post", "body", BlockEditOptions{Start: 1, DryRun: dry})
				case "move":
					_, err = MoveBlock(root, "docs/post", "title", BlockEditOptions{Start: 1, After: ptrString("last"), DryRun: dry})
				case "renumber":
					_, err = RenumberBlocks(root, "docs/post", 1, dry)
				}
				if err != nil {
					t.Fatal(err)
				}
				raw, err := os.ReadFile(attachment)
				if err != nil || string(raw) != "attachment\n" {
					t.Fatalf("attachment %q: %v", raw, err)
				}
				info, err := os.Stat(attachment)
				if err != nil || info.Mode().Perm() != 0o600 || !os.SameFile(original, info) {
					t.Fatalf("attachment identity or permissions changed: %v", err)
				}
				if target, err := os.Readlink(link); err != nil || target != "missing-target" {
					t.Fatalf("link %q: %v", target, err)
				}
				if raw, err := os.ReadFile(filepath.Join(root, "docs/post/.hidden.md")); err != nil || string(raw) != "hidden\n" {
					t.Fatalf("hidden %q: %v", raw, err)
				}
			}
		})
	}
}

func TestBlockRewriteRefusesPreservedDestination(t *testing.T) {
	for _, dry := range []bool{true, false} {
		root := t.TempDir()
		putContent(t, root, "docs/post/01-title.md", "title")
		target := filepath.Join(root, "docs/post/02-body.md")
		if err := os.Symlink("absent", target); err != nil {
			t.Fatal(err)
		}
		if _, err := NewBlock(root, "docs/post", "body", BlockEditOptions{Start: 1, DryRun: dry}); err == nil {
			t.Fatal("accepted preserved destination collision")
		}
		if raw, err := os.ReadFile(filepath.Join(root, "docs/post/01-title.md")); err != nil || string(raw) != "title" {
			t.Fatal("changed source", err)
		}
		if _, err := os.Readlink(target); err != nil {
			t.Fatal(err)
		}
	}
}

func TestBlockRewritePreservesAttachment(t *testing.T) {
	for _, operation := range []string{"new", "move", "renumber"} {
		t.Run(operation, func(t *testing.T) {
			root := t.TempDir()
			putContent(t, root, "docs/post/01-title.md", "title")
			putContent(t, root, "docs/post/09-last.md", "last")
			putContent(t, root, "docs/post/media/sample.txt", "attachment")
			var err error
			switch operation {
			case "new":
				_, err = NewBlock(root, "docs/post", "body", BlockEditOptions{Start: 1})
			case "move":
				_, err = MoveBlock(root, "docs/post", "title", BlockEditOptions{Start: 1, After: ptrString("last")})
			case "renumber":
				_, err = RenumberBlocks(root, "docs/post", 1, false)
			}
			if err != nil {
				t.Fatal(err)
			}
			if raw, err := os.ReadFile(filepath.Join(root, "docs/post/media/sample.txt")); err != nil || string(raw) != "attachment" {
				t.Fatalf("attachment lost: %q %v", raw, err)
			}
		})
	}
}

func TestBlockRewriteRetainsMarkdownAddedAfterRead(t *testing.T) {
	for _, dry := range []bool{true, false} {
		for _, collision := range []bool{false, true} {
			t.Run(fmt.Sprintf("dry=%t/collision=%t", dry, collision), func(t *testing.T) {
				root := t.TempDir()
				putContent(t, root, "docs/post/09-title.md", "original")
				files, err := ListSectionFiles(root, "docs/post")
				if err != nil {
					t.Fatal(err)
				}
				blocks, err := readBlocks(root, "docs/post", files)
				if err != nil {
					t.Fatal(err)
				}
				blocks[0].name = blockSlug(blocks[0].name)
				added := "new-notes.md"
				if collision {
					added = "01-title.md"
				}
				putContent(t, root, "docs/post/"+added, "new content")
				_, err = rewriteBlocks(root, "docs/post", blocks, files, 1, dry)
				if collision && err == nil {
					t.Fatal("accepted collision with unread Markdown")
				}
				if !collision && err != nil {
					t.Fatal(err)
				}
				if raw, err := os.ReadFile(filepath.Join(root, "docs/post", added)); err != nil || string(raw) != "new content" {
					t.Fatalf("unread Markdown lost: %q, %v", raw, err)
				}
				if dry || collision {
					if raw, err := os.ReadFile(filepath.Join(root, "docs/post/09-title.md")); err != nil || string(raw) != "original" {
						t.Fatal("original changed", err)
					}
				}
			})
		}
	}
}
