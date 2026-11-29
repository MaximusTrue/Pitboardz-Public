
.DEFAULT_GOAL := package
DLL_NAME = output/mxbikes.dll
DLO_NAME = output/pitboardz.dlo
INSTALLER_NAME = output/pitboardz.exe
INSTALLER_PAYLOAD = cmd/pitboardz-installer/payload
INSTALLER_MANIFEST = cmd/pitboardz-installer/pitboardz.generated.manifest
INSTALLER_RSRC = cmd/pitboardz-installer/rsrc_windows_amd64.syso
OPENAL_DIR = third_party/openal-soft/1.25.2
BUILD_TAGS ?=
GO_BUILD_TAGS = $(if $(strip $(BUILD_TAGS)),-tags "$(BUILD_TAGS)",)
ifeq ($(OS),Windows_NT)
WINDRES ?= windres
else
WINDRES ?= x86_64-w64-mingw32-windres
endif

.PHONY: win dlo overlay installer package package\:production clean

win: dlo

dlo:
	@echo "Creating dlo..."
	@GOOS=windows \
	GOARCH=amd64 \
	CGO_ENABLED=1 \
	CC=x86_64-w64-mingw32-gcc \
	CXX=x86_64-w64-mingw32-g++ \
	go build $(GO_BUILD_TAGS) -buildmode=c-shared -o $(DLL_NAME) ./src
	@# Duplicate the DLL with .dlo extension
	@cp $(DLL_NAME) $(DLO_NAME)
	@# Remove intermediate build artifacts, only pitboardz.dlo is needed
	@rm -f $(DLL_NAME) output/mxbikes.h output/mxbikes.dlo

overlay:
	@cd apps/pitboardz-overlay && bun install --frozen-lockfile --linker hoisted
	@cd apps/pitboardz-overlay && bun run package:windows
	@go run ./cmd/pitboardz-overlay-payload

installer: dlo overlay
	@echo "Creating installer..."
	@mkdir -p $(INSTALLER_PAYLOAD)/pitboardz_data
	@cp $(DLO_NAME) $(INSTALLER_PAYLOAD)/pitboardz.dlo
	@cp pitboardz_data/pointer.tga $(INSTALLER_PAYLOAD)/pitboardz_data/pointer.tga
	@cp pitboardz_data/pointer_shadow.tga $(INSTALLER_PAYLOAD)/pitboardz_data/pointer_shadow.tga
	@cp pitboardz_data/FontFix_CqMono.fnt $(INSTALLER_PAYLOAD)/pitboardz_data/FontFix_CqMono.fnt
	@cp $(OPENAL_DIR)/soft_oal.dll $(INSTALLER_PAYLOAD)/soft_oal.dll
	@cp $(OPENAL_DIR)/COPYING $(INSTALLER_PAYLOAD)/OpenAL-Soft-COPYING.txt
	@sed "s/@VERSION@/$$(tr -d '\r\n' < VERSION)/g" cmd/pitboardz-installer/pitboardz.exe.manifest > $(INSTALLER_MANIFEST)
	@$(WINDRES) cmd/pitboardz-installer/pitboardz.rc -O coff -o $(INSTALLER_RSRC)
	@GOOS=windows \
	GOARCH=amd64 \
	CGO_ENABLED=0 \
	go build -o $(INSTALLER_NAME) ./cmd/pitboardz-installer
	@echo "Completed! 🚀"

package: installer

package\:production: BUILD_TAGS = production
package\:production: installer

clean:
	@echo "Cleaning..."
	rm -f $(DLL_NAME) $(DLO_NAME) $(INSTALLER_NAME) output/mxbikes.h
	rm -f $(INSTALLER_RSRC) $(INSTALLER_MANIFEST)
	rm -f $(INSTALLER_PAYLOAD)/pitboardz.dlo
	rm -f $(INSTALLER_PAYLOAD)/overlay.zip
	rm -f $(INSTALLER_PAYLOAD)/soft_oal.dll $(INSTALLER_PAYLOAD)/OpenAL-Soft-COPYING.txt
	rm -rf $(INSTALLER_PAYLOAD)/pitboardz_data
	@echo "Done cleaning! 🧹"
