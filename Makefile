.PHONY: build-js build-wasi test verificar verificar-ui verificar-todo servir

build-js:
	./scripts/build.sh js

build-wasi:
	./scripts/build.sh wasi

test:
	./scripts/test.sh

verificar: build-js build-wasi test

verificar-ui:
	node scripts/cdp-check.mjs
	node scripts/engine-check.mjs

verificar-todo: verificar verificar-ui

servir:
	python3 scripts/servir.py
