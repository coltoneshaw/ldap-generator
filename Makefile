.PHONY: build clean

build:
	@mkdir -p bin
	go build -o bin/ldap-generate

clean:
	rm -rf bin
