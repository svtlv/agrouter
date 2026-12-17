# Install commands

This file holds the three installer commands. Print the one that fits the machine. Run it only after the user says yes to that exact command.

The installers are in [the install section of the README](https://github.com/svtlv/agrouter/blob/master/README.md#install). The README is the source of truth. If a command here differs from the README, use the README and tell the user.

## Choose one installer

| Machine | Installer |
|---|---|
| Windows | `install-windows.ps1` |
| macOS or Linux, `brew` on the path | Homebrew |
| Other macOS or Linux | `install.sh` |

Linux packages, release archives and Go are not run by this skill. Point the user to the README sections and stop.

## Homebrew

Read [the Homebrew section](https://github.com/svtlv/agrouter/blob/master/README.md#homebrew-macos-and-linux) first. The commands tap the repository and install the cask.

```installer
brew tap svtlv/agrouter https://github.com/svtlv/agrouter.git
brew install --cask agrouter
```

## Linux and macOS script

The script is `scripts/install.sh` in the repository. Tell the user that they can read it before they run it. The script checks the SHA-256 checksum of the archive and installs into the user directory. It needs no root access.

Read [the script section](https://github.com/svtlv/agrouter/blob/master/README.md#linux-and-macos-installer) first.

```installer
curl -fsSL https://raw.githubusercontent.com/svtlv/agrouter/master/scripts/install.sh | sh
```

## Windows script

The script is `scripts/install-windows.ps1` in the repository. Tell the user that they can read it before they run it. Run it in PowerShell. It needs no administrator rights.

Read [the Windows section](https://github.com/svtlv/agrouter/blob/master/README.md#windows-installer) first.

```installer
irm https://raw.githubusercontent.com/svtlv/agrouter/master/scripts/install-windows.ps1 | iex
```

## Pin a release or an install directory

Both scripts read two variables from the environment: `AGROUTER_VERSION` selects a release tag. `AGROUTER_INSTALL_DIR` selects the install directory.

Do not add these variables to a command yourself. If the user wants them, send the user to the README section of the installer. The user sets them first and then runs the command.

## Update

Update agrouter the same way it was installed. Find the path of the `agrouter` executable first.

| Installed with | Update |
|---|---|
| Homebrew (`brew list` names agrouter) | Tell the user to run the update commands in [the Homebrew section](https://github.com/svtlv/agrouter/blob/master/README.md#homebrew-macos-and-linux). |
| `install.sh` or `install-windows.ps1` | Run the same installer again, from its section above. Ask for a clear yes first. |
| Linux package, release archive or Go | Send the user to [the install section](https://github.com/svtlv/agrouter/blob/master/README.md#install). |

Do not mix two ways. A second install leaves two executables, and the older one can come first on `PATH`. If you cannot tell how agrouter was installed, ask the user.

## After the install

Run `agrouter --version`. After an update, it must print the new version. If the shell says the command is not found, the install directory is not on `PATH`. Tell the user to open a new terminal. If that does not help, tell the user to add the install directory to `PATH`.
