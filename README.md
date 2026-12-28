# omadaclient

[![CI](https://github.com/kwitsch/omadaclient/actions/workflows/ci.yml/badge.svg)](https://github.com/kwitsch/omadaclient/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/kwitsch/omadaclient.svg)](https://pkg.go.dev/github.com/kwitsch/omadaclient)

Go client for the web API of a TP-Link [Omada](https://www.tp-link.com/en/omada-sdn/) controller. It uses the API of the web interface (`/api/v2`), not the official Omada Open API, and covers only what other projects needed so far: devices, clients and networks of one site, all read-only.

## Installation

```bash
go get github.com/kwitsch/omadaclient
```

## Usage

```go
package main

import (
	"fmt"
	"log"
	"os"

	"github.com/kwitsch/omadaclient"
)

func main() {
	client, err := omadaclient.NewSiteClient(
		"https://192.168.0.2",       // controller
		"Home",                      // site as shown in the web interface
		"api-user",                  // user name
		os.Getenv("OMADA_PASSWORD"), // password
		true,                        // skipVerify: accept a self-signed certificate
		false,                       // verbose
	)
	if err != nil {
		log.Fatal(err)
	}
	defer client.Close()

	clients, err := client.GetClients(false)
	if err != nil {
		log.Fatal(err)
	}

	for _, c := range *clients {
		fmt.Println(c.Name, c.IP)
	}
}
```

| Method                                   | Result                                                               |
| ---------------------------------------- | -------------------------------------------------------------------- |
| `GetApiInfo`                             | version and ID of the controller; needs no login                     |
| `GetUserInfo`                            | user of the session with the sites it can access                     |
| `GetDevices`                             | gateways, switches and access points of the site                     |
| `GetDeviceDetails`                       | details of one device, for example the LAN addresses of a gateway    |
| `GetClients`                             | active clients                                                       |
| `GetClientDetails`                       | details of one client                                                |
| `GetNetworks`                            | LAN networks                                                         |
| `StartSession`, `EndSession`, `Close`    | log in and out; the other methods log in on their own when necessary |
| `HasActiveSession`                       | whether the session is still valid                                   |

`GetDevices(true)` and `GetClients(true)` send one more request for each entry and return the details as well.

## Notes

- Create a separate user for API access.
- An empty site name selects the site with the ID `Default` and is not checked. A name is looked up in the sites of the user; a site the user cannot access is an error.
- TLS certificates are verified unless `skipVerify` is `true`. A controller usually has a self-signed certificate and then needs `true`. The connection is encrypted in that case, but another device in the network can pretend to be the controller and read the password.
- A request ends with an error after 30 seconds.
- `verbose` prints every response, including session tokens. Use it only for debugging.
- A `SiteClient` is not safe for concurrent use.
- Errors are returned and also printed to the standard output.

## Development

Requires the Go version from `go.mod`.

```bash
go test ./...
golangci-lint run
```

[AGENTS.md](AGENTS.md) describes the structure and the rules of the repository.

## License

[The Unlicense](LICENSE)
