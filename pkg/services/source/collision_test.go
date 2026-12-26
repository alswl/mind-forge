package source

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestAddProtectsOccupiedDestination(t *testing.T) {
	for _, layout := range []string{"sources", "provenance"} {
		for _, mode := range []string{"copy", "link", "url"} {
			for _, occupant := range []string{"file", "dangling", "owned"} {
				for _, force := range []bool{false, true} {
					t.Run(layout+"/"+mode+"/"+occupant+"/force="+map[bool]string{true: "yes", false: "no"}[force], func(t *testing.T) {
						project := sourceProject(t)
						putSource(t, project, "mind.yaml", "schema: '1'\nlayout:\n  sources: "+layout+"\n")
						input := putSource(t, t.TempDir(), "note.txt", "new")
						kind, filename := "file", "note.txt"
						if mode == "url" {
							kind, filename = "web", "note.html"
							input = "https://example.invalid/note"
						}
						relative := filepath.ToSlash(filepath.Join(layout, kind, filename))
						destination := putSource(t, project, relative, "original")
						if occupant == "dangling" {
							if err := os.Remove(destination); err != nil {
								t.Fatal(err)
							}
							if err := os.Symlink("missing", destination); err != nil {
								t.Fatal(err)
							}
						}
						if occupant == "owned" {
							putSource(t, project, "mind-index.yaml", "schema: '1'\nsources:\n  other: {name: other, type: "+kind+", path: "+relative+"}\n")
						}
						before, _ := os.ReadFile(filepath.Join(project, "mind-index.yaml"))
						service := fixedService()
						calls := 0
						service.Acquire = func(context.Context, string, AcquisitionOptions) ([]byte, error) { calls++; return []byte("new"), nil }
						name := "note"
						result, err := service.Add(context.Background(), project, project, project, input, AddOptions{Name: &name, Link: mode == "link", Force: force})
						allowed := force && occupant != "owned"
						if !allowed {
							if err == nil {
								t.Fatal("occupied destination accepted without authorization")
							}
							after, _ := os.ReadFile(filepath.Join(project, "mind-index.yaml"))
							if string(after) != string(before) {
								t.Fatal("index changed")
							}
							if calls != 0 {
								t.Fatal("acquired URL before collision rejection")
							}
							if occupant == "dangling" {
								target, e := os.Readlink(destination)
								if e != nil || target != "missing" {
									t.Fatalf("lost dangling link: %q %v", target, e)
								}
							} else {
								raw, _ := os.ReadFile(destination)
								if string(raw) != "original" {
									t.Fatalf("lost original: %q", raw)
								}
							}
						} else {
							if err != nil {
								t.Fatal(err)
							}
							if !result.Replaced {
								t.Fatal("replacement not reported")
							}
							raw, e := os.ReadFile(destination)
							if e != nil || string(raw) != "new" {
								t.Fatalf("replacement: %q %v", raw, e)
							}
						}
					})
				}
			}
		}
	}
}

func TestAddPublicationRollback(t *testing.T) {
	for _, link := range []bool{false, true} {
		for _, force := range []bool{false, true} {
			t.Run(map[bool]string{true: "link", false: "copy"}[link]+map[bool]string{true: "force", false: "new"}[force], func(t *testing.T) {
				project := sourceProject(t)
				input := putSource(t, t.TempDir(), "note.txt", "new")
				dest := filepath.Join(project, "sources/file/note.txt")
				if force {
					putSource(t, project, "sources/file/note.txt", "original")
				}
				service := fixedService()
				failure := errors.New("injected index failure")
				service.WriteIndex = func(string, []byte) error { return failure }
				_, err := service.Add(context.Background(), project, project, project, input, AddOptions{Link: link, Force: force})
				if !errors.Is(err, failure) {
					t.Fatalf("%v", err)
				}
				if force {
					raw, _ := os.ReadFile(dest)
					if string(raw) != "original" {
						t.Fatalf("rollback lost original: %q", raw)
					}
				} else if _, err := os.Lstat(dest); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("rollback left destination: %v", err)
				}
			})
		}
	}
}

func TestURLPublicationRejectsLateCollision(t *testing.T) {
	project := sourceProject(t)
	service := fixedService()
	name := "note"
	destination := filepath.Join(project, "sources/web/note.html")
	service.Acquire = func(context.Context, string, AcquisitionOptions) ([]byte, error) {
		putSource(t, project, "sources/web/note.html", "original")
		return []byte("new"), nil
	}
	_, err := service.Add(context.Background(), project, project, project, "https://example.invalid/note", AddOptions{Name: &name})
	if !errors.Is(err, os.ErrExist) {
		t.Fatalf("late collision: %v", err)
	}
	raw, _ := os.ReadFile(destination)
	if string(raw) != "original" {
		t.Fatalf("lost original: %q", raw)
	}
}

func TestForcedAddRetainsPriorFileReferencedByAnotherSource(t *testing.T) {
	project := sourceProject(t)
	putSource(t, project, "sources/file/old.txt", "original")
	putSource(t, project, "mind-index.yaml", "schema: '1'\nsources:\n  note: {name: note, type: file, path: sources/file/old.txt}\n  other: {name: other, type: file, path: sources/file/old.txt}\n")
	input := putSource(t, t.TempDir(), "new.txt", "new")
	name := "note"
	_, err := fixedService().Add(context.Background(), project, project, project, input, AddOptions{Name: &name, Force: true})
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(project, "sources/file/old.txt"))
	if err != nil || string(raw) != "original" {
		t.Fatalf("lost referenced evidence: %q %v", raw, err)
	}
}

func TestForcedAddCleanupStaysWithinEffectiveSources(t *testing.T) {
	for _, layout := range []string{"sources", "provenance"} {
		for _, old := range []string{"docs/b.md", "../outside.md", "absolute", "sources/file/legacy.txt", "managed", "parent-link", "shared-alias", "url-only", "linked"} {
			t.Run(layout+"/"+old, func(t *testing.T) {
				project := sourceProject(t)
				putSource(t, project, "mind.yaml", "schema: '1'\nlayout:\n  sources: "+layout+"\n")
				oldPath := old
				switch old {
				case "absolute":
					oldPath = filepath.Join(t.TempDir(), "author.md")
				case "managed", "linked", "shared-alias":
					oldPath = layout + "/file/old.txt"
				case "parent-link":
					oldPath = layout + "/redirect/b.md"
				case "url-only":
					oldPath = layout + "/file/url-shaped.txt"
				}
				target := joinPath(project, oldPath)
				if old == "parent-link" {
					putSource(t, project, "docs/b.md", "original")
					if err := os.MkdirAll(filepath.Join(project, layout), 0755); err != nil {
						t.Fatal(err)
					}
					if err := os.Symlink(filepath.Join(project, "docs"), filepath.Join(project, layout, "redirect")); err != nil {
						t.Fatal(err)
					}
				} else {
					if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(target, []byte("original"), 0644); err != nil {
						t.Fatal(err)
					}
				}
				if old == "linked" {
					if err := os.Remove(target); err != nil {
						t.Fatal(err)
					}
					author := putSource(t, t.TempDir(), "author.txt", "original")
					if err := os.Symlink(author, target); err != nil {
						t.Fatal(err)
					}
					target = author
				}
				entry := "path: '" + oldPath + "'"
				if old == "url-only" {
					entry = "url: '" + oldPath + "'"
				}
				index := "schema: '1'\nsources:\n  incoming: {name: incoming, type: file, " + entry + "}\n"
				if old == "shared-alias" {
					if err := os.Symlink("file", filepath.Join(project, layout, "alias")); err != nil {
						t.Fatal(err)
					}
					index += "  other: {name: other, type: file, path: " + layout + "/alias/old.txt}\n"
				}
				putSource(t, project, "mind-index.yaml", index)
				input := putSource(t, t.TempDir(), "second.txt", "new")
				name := "incoming"
				service := fixedService()
				service.Acquire = func(context.Context, string, AcquisitionOptions) ([]byte, error) { return []byte("new"), nil }
				if old == "url-only" {
					input = "https://example.invalid/new"
				}
				_, err := service.Add(context.Background(), project, project, project, input, AddOptions{Name: &name, Force: true})
				if err != nil {
					t.Fatal(err)
				}
				shouldRemove := old == "managed" || (old == "sources/file/legacy.txt" && layout == "sources")
				if shouldRemove {
					if _, err := os.Lstat(target); !errors.Is(err, os.ErrNotExist) {
						t.Fatalf("managed old file remains: %v", err)
					}
				} else {
					raw, err := os.ReadFile(target)
					if err != nil || string(raw) != "original" {
						t.Fatalf("author evidence lost: %q %v", raw, err)
					}
				}
			})
		}
	}
}

func TestURLCustomLayoutAddAndReplace(t *testing.T) {
	project := sourceProject(t)
	putSource(t, project, "mind.yaml", "schema: '1'\nlayout:\n  sources: provenance\n")
	name := "incoming"
	service := fixedService()
	service.Acquire = func(context.Context, string, AcquisitionOptions) ([]byte, error) { return []byte("new"), nil }
	first, err := service.Add(context.Background(), project, project, project, "https://example.invalid/a", AddOptions{Name: &name})
	if err != nil {
		t.Fatal(err)
	}
	if *first.Source.Path != "provenance/web/incoming.html" {
		t.Fatalf("wrong path: %v", first.Source.Path)
	}
	kind := "rss"
	second, err := service.Add(context.Background(), project, project, project, "https://example.invalid/feed", AddOptions{Name: &name, Kind: &kind, Force: true})
	if err != nil {
		t.Fatal(err)
	}
	if *second.Source.Path != "provenance/rss/incoming.xml" {
		t.Fatalf("wrong path: %s", *second.Source.Path)
	}
	if _, err := os.Lstat(joinPath(project, *first.Source.Path)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("prior URL file not cleaned: %v", err)
	}
	if _, err := os.Lstat(filepath.Join(project, "sources")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("wrote default layout: %v", err)
	}
}

func TestAddRejectsDestinationParentOutsideSources(t *testing.T) {
	for _, mode := range []string{"copy", "link", "url"} {
		t.Run(mode, func(t *testing.T) {
			project := sourceProject(t)
			putSource(t, project, "docs/note.txt", "original")
			if err := os.MkdirAll(filepath.Join(project, "sources"), 0755); err != nil {
				t.Fatal(err)
			}
			kind := "file"
			if mode == "url" {
				kind = "web"
			}
			if err := os.Symlink(filepath.Join(project, "docs"), filepath.Join(project, "sources", kind)); err != nil {
				t.Fatal(err)
			}
			input := putSource(t, t.TempDir(), "note.txt", "new")
			name := "note"
			service := fixedService()
			calls := 0
			service.Acquire = func(context.Context, string, AcquisitionOptions) ([]byte, error) { calls++; return []byte("new"), nil }
			if mode == "url" {
				input = "https://example.invalid/note"
			}
			_, err := service.Add(context.Background(), project, project, project, input, AddOptions{Name: &name, Force: true, Link: mode == "link"})
			if err == nil {
				t.Fatal("accepted parent outside sources")
			}
			if calls != 0 {
				t.Fatal("acquired before validation")
			}
			raw, _ := os.ReadFile(filepath.Join(project, "docs/note.txt"))
			if string(raw) != "original" {
				t.Fatal("author file overwritten")
			}
		})
	}
}

func TestURLRejectsParentRedirectedDuringAcquisition(t *testing.T) {
	project := sourceProject(t)
	author := putSource(t, project, "docs/note.html", "original")
	service := fixedService()
	service.Acquire = func(context.Context, string, AcquisitionOptions) ([]byte, error) {
		if err := os.MkdirAll(filepath.Join(project, "sources"), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(project, "docs"), filepath.Join(project, "sources/web")); err != nil {
			t.Fatal(err)
		}
		return []byte("new"), nil
	}
	name := "note"
	_, err := service.Add(context.Background(), project, project, project, "https://example.invalid/note", AddOptions{Name: &name, Force: true})
	if err == nil {
		t.Fatal("accepted redirected URL parent")
	}
	raw, err := os.ReadFile(author)
	if err != nil || string(raw) != "original" {
		t.Fatalf("lost author file: %q %v", raw, err)
	}
}

func TestAddProtectsIndexedDestinationAliases(t *testing.T) {
	for _, alias := range []string{"parent", "hardlink", "symlink"} {
		t.Run(alias, func(t *testing.T) {
			project := sourceProject(t)
			destination := putSource(t, project, "sources/file/note.txt", "original")
			relative := "sources/alias/note.txt"
			switch alias {
			case "parent":
				if err := os.Symlink("file", filepath.Join(project, "sources/alias")); err != nil {
					t.Fatal(err)
				}
			case "hardlink", "symlink":
				relative = "sources/file/other.txt"
				var err error
				if alias == "hardlink" {
					err = os.Link(destination, joinPath(project, relative))
				} else {
					err = os.Symlink("note.txt", joinPath(project, relative))
				}
				if err != nil {
					t.Fatal(err)
				}
			}
			putSource(t, project, "mind-index.yaml", "schema: '1'\nsources:\n  other: {name: other, type: file, path: "+relative+"}\n")
			input := putSource(t, t.TempDir(), "note.txt", "new")
			_, err := fixedService().Add(context.Background(), project, project, project, input, AddOptions{Force: true})
			if err == nil {
				t.Fatal("overwrote another indexed source via alias")
			}
			raw, _ := os.ReadFile(destination)
			if string(raw) != "original" {
				t.Fatal("lost indexed original")
			}
		})
	}
}
