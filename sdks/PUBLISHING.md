# Publishing Guide

Assumption used: the SDK repos and package ownership will live under the current GitHub owner from this repo, `Bafredo`.

Recommended public repositories:

- `github.com/Bafredo/devsms-node`
- `github.com/Bafredo/devsms-python`
- `github.com/Bafredo/devsms-php`
- `github.com/Bafredo/devsms-go`
- `github.com/Bafredo/devsms-java`

Create those repositories first.

If you use GitHub CLI:

```bash
gh repo create Bafredo/devsms-node --public
gh repo create Bafredo/devsms-python --public
gh repo create Bafredo/devsms-php --public
gh repo create Bafredo/devsms-go --public
gh repo create Bafredo/devsms-java --public
```

If you prefer the web UI, create five empty public repositories with those exact names before you push the subtree branches.

## Split each SDK out of this monorepo

Create a clean branch per SDK from the matching subdirectory:

```bash
git subtree split --prefix=sdks/nodejs -b release/sdk-nodejs
git subtree split --prefix=sdks/python -b release/sdk-python
git subtree split --prefix=sdks/php -b release/sdk-php
git subtree split --prefix=sdks/go -b release/sdk-go
git subtree split --prefix=sdks/java -b release/sdk-java
```

Push each branch to its own repository:

```bash
git push git@github.com:Bafredo/devsms-node.git release/sdk-nodejs:main
git push git@github.com:Bafredo/devsms-python.git release/sdk-python:main
git push git@github.com:Bafredo/devsms-php.git release/sdk-php:main
git push git@github.com:Bafredo/devsms-go.git release/sdk-go:main
git push git@github.com:Bafredo/devsms-java.git release/sdk-java:main
```

## Registry targets

### Node.js

- Repository: `github.com/Bafredo/devsms-node`
- Package: `@bafredo/devsms`
- Registry: npm

Publish:

```bash
cd sdks/nodejs
npm login
npm publish --access public
```

### Python

- Repository: `github.com/Bafredo/devsms-python`
- Package: `bafredo-devsms`
- Registry: PyPI

Publish:

```bash
cd sdks/python
python3 -m pip install --upgrade build twine
python3 -m build
python3 -m twine upload dist/*
```

### PHP

- Repository: `github.com/Bafredo/devsms-php`
- Package: `bafredo/devsms`
- Registry: Packagist

Publish:

1. Push the repo to GitHub.
2. Tag a release:

```bash
git tag v0.1.0
git push origin v0.1.0
```

3. Submit `https://github.com/Bafredo/devsms-php` to Packagist.
4. Turn on the Packagist GitHub webhook so future tags sync automatically.

### Go

- Repository: `github.com/Bafredo/devsms-go`
- Module: `github.com/Bafredo/devsms-go`
- Registry: public Go module proxy via Git tags

Publish:

```bash
cd sdks/go
git tag v0.1.0
git push origin v0.1.0
```

After the repo is public, consumers can install:

```bash
go get github.com/Bafredo/devsms-go@v0.1.0
```

### Java

- Repository: `github.com/Bafredo/devsms-java`
- Coordinates: `io.github.bafredo:devsms`
- Registry: GitHub Packages first, Maven Central later if you want public index distribution

Publish to GitHub Packages:

1. Create a GitHub personal access token with `write:packages`.
2. Add Maven `settings.xml` credentials for the GitHub server id you choose.
   This SDK is already configured with the repository id `github`, so your credentials should use that same id.
3. Run:

```bash
cd sdks/java
mvn -DskipTests deploy
```

For Maven Central later, keep the same group/artifact and add:

- GPG signing
- Sonatype Central Portal account
- `maven-gpg-plugin`
- `nexus-staging` or Central publishing config

## Release discipline

Keep all five SDKs versioned together at first.

Recommended first release flow:

1. Update version in each SDK to `0.1.0`
2. Push each split repo
3. Publish Node and Python first
4. Publish PHP by tag
5. Publish Go by tag
6. Publish Java with Maven deploy

## If you change ownership later

If you decide not to publish under `Bafredo`, update:

- npm scope in `sdks/nodejs/package.json`
- Python name in `sdks/python/pyproject.toml`
- Composer vendor in `sdks/php/composer.json`
- Go module path in `sdks/go/go.mod`
- Java `groupId` in `sdks/java/pom.xml`
