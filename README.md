# omadaclient

[![CI](https://github.com/kwitsch/omadaclient/actions/workflows/ci.yml/badge.svg)](https://github.com/kwitsch/omadaclient/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/kwitsch/omadaclient.svg)](https://pkg.go.dev/github.com/kwitsch/omadaclient)

Go client for a TP-Link [Omada](https://www.tp-link.com/en/omada-sdn/) controller. It covers only what other projects needed so far: devices, clients and networks of one site, all read-only.

There are two clients with the same methods for these data:

| Client          | API                                                                                      | Login                                       |
| --------------- | ---------------------------------------------------------------------------------------- | ------------------------------------------- |
| `OpenAPIClient` | official [Omada Open API](https://omada-northbound-docs.tplinkcloud.com/) (`/openapi/v1`) | API key, or client ID and client secret     |
| `SiteClient`    | API of the web interface (`/api/v2`), which TP-Link does not document                    | user name and password                      |

Prefer `OpenAPIClient` if the controller supports the Open API.

## Installation

```bash
go get github.com/kwitsch/omadaclient
```

## Usage

### Open API

Create a credential in the controller at **Settings > Platform Integration > Open API**, with the permission to view the site. The mode **API Key** needs controller 6.4 or later; use the mode **Client** with an earlier one.

```go
client, err := omadaclient.NewOpenAPIClient(
	"https://192.168.0.2:8043", // controller, see "Interface Access Address" of the credential
	"Home",                     // site as shown in the web interface
	omadaclient.OpenAPICredentials{
		APIKey: os.Getenv("OMADA_API_KEY"), // or ClientID and ClientSecret
	},
	true,  // skipVerify: accept a self-signed certificate
	false, // verbose
)
```

It has the methods `GetApiInfo`, `GetDevices`, `GetDeviceDetails`, `GetClients`, `GetClientDetails`, `GetNetworks` and `Close` of the table below. `Close` does nothing, because there is no session. Differences to `SiteClient`:

- Fields that the Open API does not have stay empty, for example `PortStats` of a device.
- `Proto` of the IPv6 configuration of a network has the names of the Open API documentation, for example `SLAAC+RDNSS`.
- An empty site name selects the primary site, or the only one. Controllers before 6.2 do not mark the primary site.
- Only local controllers are supported, not the cloud-based controller.

### Web API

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

- Create a separate user or credential for API access.
- With `SiteClient`, an empty site name selects the site with the ID `Default` and is not checked. A name is looked up in the sites of the user; a site the user cannot access is an error.
- TLS certificates are verified unless `skipVerify` is `true`. A controller usually has a self-signed certificate and then needs `true`. The connection is encrypted in that case, but another device in the network can pretend to be the controller and read the password or the credential.
- A request ends with an error after 30 seconds.
- `verbose` prints every response, including session and access tokens. Use it only for debugging.
- The clients are not safe for concurrent use.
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
