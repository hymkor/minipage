ifeq ($(OS),Windows_NT)
    SHELL=CMD.EXE
    SET=set
    DEL=del
    NUL=nul
    CP=copy
else
    SET=export
    DEL=rm
    NUL=/dev/null
    CP=cp
endif

GO=go
NAME:=$(notdir $(CURDIR))
VERSION:=$(shell git describe --tags 2>$(NUL) || echo v0.0.0)
GOOPT:=-ldflags "-s -w -X main.version=$(VERSION)"
EXE:=$(shell $(GO) env GOEXE)

all:
	$(GO) fmt ./...
	$(SET) "CGO_ENABLED=0" && $(GO) build $(GOOPT)

test:
	$(GO) test -v

_dist:
	$(SET) "CGO_ENABLED=0" && $(GO) build $(GOOPT)
	zip -9 $(NAME)-$(VERSION)-$(GOOS)-$(GOARCH).zip $(NAME)$(EXE)

dist:
	$(SET) "GOOS=darwin"  && $(SET) "GOARCH=amd64" && $(MAKE) _dist
	$(SET) "GOOS=darwin"  && $(SET) "GOARCH=arm64" && $(MAKE) _dist
	$(SET) "GOOS=freebsd" && $(SET) "GOARCH=amd64" && $(MAKE) _dist
	$(SET) "GOOS=linux"   && $(SET) "GOARCH=386"   && $(MAKE) _dist
	$(SET) "GOOS=linux"   && $(SET) "GOARCH=amd64" && $(MAKE) _dist
	$(SET) "GOOS=windows" && $(SET) "GOARCH=386"   && $(MAKE) _dist
	$(SET) "GOOS=windows" && $(SET) "GOARCH=amd64" && $(MAKE) _dist

clean:
	$(DEL) *.zip $(NAME)$(EXE)

bump:
	$(GO) run github.com/hymkor/latest-notes@latest -suffix "-goinstall" -gosrc main CHANGELOG*.md > version.go
	$(CP) index.md    README.md
	$(CP) index_ja.md README_ja.md

manifest:
	$(GO) run github.com/hymkor/make-scoop-manifest@latest *-windows-*.zip > $(NAME).json

release:
	$(GO) run github.com/hymkor/latest-notes@latest | gh release create -d --notes-file - -t $(VERSION) $(VERSION) $(wildcard $(NAME)-$(VERSION)-*.zip)

_docs:
	"./minipage" -timestamp-of $(TARGET).md -outline-in-sidebar -readme-to-index -title "Minipage - Minimal Static Page Generator ($(TARGET))" -o docs/$(TARGET).html $(TARGET).md

# Use `index(_ja).md` as both the draft for the next version of 
# `README(_ja).md` and the source for `docs/index(_ja).html`.

docs:
	$(MAKE) _docs TARGET=index
	$(MAKE) _docs TARGET=index_ja
	$(MAKE) _docs TARGET=CHANGELOG
	$(MAKE) _docs TARGET=CHANGELOG_ja

readme:
	$(GO) run github.com/hymkor/example-into-readme@latest -target index.md

.PHONY: all test dist _dist clean manifest release docs
