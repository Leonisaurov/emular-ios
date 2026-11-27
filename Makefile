.PHONY: build-js build-wasi test verificar

build-js:
	./scripts/build.sh js

build-wasi:
	./scripts/build.sh wasi

test:
	./scripts/test.sh

verificar: build-js build-wasi test
