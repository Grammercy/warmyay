.PHONY: build test integration package
build:
	go build -trimpath -o warmyay .
test:
	go test ./...
integration: build
	bash tests/cache.sh
package:
	makepkg -Ccf
