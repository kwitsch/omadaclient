# Repository instructions

## Language

Keep this repository entirely in English: all text, code, identifiers, comments, log messages, documentation, commit messages, branch names, pull request titles and descriptions, issues, and review comments. This applies even when the conversation with the user is in another language.

## Project

A Go library for the web API and the official Open API of a TP-Link Omada controller. `README.md` describes how it is used. [OmadaSiteDns](https://github.com/kwitsch/OmadaSiteDns) depends on it.

| Path            | Content                                                                   |
| --------------- | ------------------------------------------------------------------------- |
| `siteclient.go` | `SiteClient`: session handling, paging and one method for each API call   |
| `openapi.go`    | `OpenAPIClient`: the same data from the official Open API                 |
| `httpclient/`   | HTTP requests, cookies, TLS setting, decoding of the response envelope    |
| `model/`        | types of the API responses                                                |
| `log/`          | prefixed messages on the standard output                                  |
| `utils/`        | conversion of values to text for `log` and for errors                     |

Every response is an envelope with `errorCode`, `msg` and `result`. An `errorCode` other than 0 is a failure; the HTTP status is not evaluated. The paths of the web API start with the controller ID from `/api/info`. A login returns a token, which is sent as the header `Csrf-Token`, and a cookie; both are needed.

The Open API is documented at <https://omada-northbound-docs.tplinkcloud.com/llms.txt>; the web API is not. Compare `OpenAPIClient` only with that documentation and do not invent endpoints or fields. It converts the answers to the types in `model/`, which follow the web API. Paths under `/openapi/v2/` and `/openapi/v3/` are deprecated: use `/openapi/v1/` with the header `api-version` where the documentation asks for it.

## Commands

```bash
go test ./...          # unit tests
go test -race ./...    # as in CI
golangci-lint run      # linters and format check
golangci-lint fmt      # format
go mod tidy -diff      # go.mod and go.sum are tidy
actionlint             # workflows
```

The race detector needs a 48-bit address space on arm64. On a Raspberry Pi it fails with `unsupported VMA range`; run the tests without `-race` there and leave the race check to CI.

## Behavior to preserve

- The module path and every exported identifier of all packages are the public API, including unusual spellings such as `SnmpSeting`, `HttpClient` and `ApiInfo`. A breaking change needs a strong reason and is named in the pull request.
- JSON tags follow the controller, not a style guide. Do not correct them.
- TLS certificates are verified by default. Only the caller switches this off, with `skipVerify`. Keep the switch: most controllers have a self-signed certificate.
- Never leave a session open after a failed setup, and never print a password, an API key or a client secret. Do not put one in a URL: URLs are part of errors and of the verbose output.
- Prefer the standard library; a new dependency needs a reason.

## Tests

- Write the test before the logic wherever possible. A bug fix starts with a regression test that fails without the fix.
- Tests never contact a real controller or any external network. `newController` in `siteclient_test.go` is a fake controller with a self-signed certificate that checks token and cookie, `newOpenController` in `openapi_test.go` is the same for the Open API; extend them for new API calls.
- Do not wait for real timeouts: use `testing/synctest`.
- Example data uses the documentation addresses `192.0.2.0/24`, never data of a real network.

## Linters

Fix a finding instead of silencing it. A `//nolint` names its linter and gives the reason. The configuration ignores the naming rule of `revive`, because the exported names cannot change.

## CI and releases

- `ci.yml` runs linters and tests with the race detector on every pull request and on `main`. It needs no secrets. `codeql-analysis.yml` runs CodeQL.
- A release is a tag `vX.Y.Z` that the owner creates.
- Actions are pinned to a commit with the version as a comment; Dependabot updates them. The versions of `golangci-lint` and `actionlint` in `ci.yml` are raised by hand.

## Commits and pull requests

- Do not commit to `main`. Work on a branch and open a pull request.
- Do not add a `Co-authored-by:` trailer or a `Generated with` footer.
