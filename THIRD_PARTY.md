# Third-party software

## Linked Go dependencies

| Module | License |
|---|---|
| [github.com/spf13/cobra](https://github.com/spf13/cobra) | Apache-2.0 |
| [github.com/spf13/pflag](https://github.com/spf13/pflag) | BSD-3-Clause |
| [github.com/inconshreveable/mousetrap](https://github.com/inconshreveable/mousetrap) | Apache-2.0 |
| [gopkg.in/yaml.v3](https://github.com/go-yaml/yaml) | MIT / Apache-2.0 |
| [golang.org/x/sys](https://pkg.go.dev/golang.org/x/sys) (Windows registry access) | BSD-3-Clause |
| [github.com/santhosh-tekuri/jsonschema](https://github.com/santhosh-tekuri/jsonschema) (tests only) | Apache-2.0 |

All are compatible with GPL-3.0.

## Run-time component (not distributed in this repository)

| Component | License | How it is used |
|---|---|---|
| [sing-box](https://github.com/SagerNet/sing-box) | GPL-3.0 with a name-use additional term | Executed as a separate child process. When binaries of sing-box are distributed together with this project, its license text and a pointer to its source must accompany them. |
