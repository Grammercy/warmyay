.PHONY: build test install uninstall
build:
	go build -trimpath -o warmyay .
test:
	go test ./...
install:
	install -Dm755 warmyay $(DESTDIR)/usr/local/bin/warmyay
	install -Dm644 -t $(DESTDIR)/etc/systemd/system systemd/warmyay-repo.*
	install -Dm644 -t $(DESTDIR)/etc/systemd/user systemd/warmyay-aur.*
uninstall:
	rm -f $(DESTDIR)/usr/local/bin/warmyay
	rm -f $(DESTDIR)/etc/systemd/system/warmyay-repo.service $(DESTDIR)/etc/systemd/system/warmyay-repo.timer
	rm -f $(DESTDIR)/etc/systemd/user/warmyay-aur.service $(DESTDIR)/etc/systemd/user/warmyay-aur.timer

.PHONY: integration
integration: build
	bash tests/cache.sh
