// Package passwords manages the encrypted password vault.
package passwords

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"sort"
	"strings"
	"syscall"
	"time"

	"github.com/urfave/cli/v3"
	"golang.org/x/term"

	"github.com/ziyan/teanode/internal/client"
	"github.com/ziyan/teanode/internal/cmd"
	"github.com/ziyan/teanode/internal/models"
	"github.com/ziyan/teanode/internal/passwords"
	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// passwordsTapPlace is where a change that needs the person's tap is done. Each
// command puts what it does in front and any word on what does work from here
// after.
const passwordsTapPlace = " is done on the Passwords page of the dashboard or in the TeaNode phone app; a command line cannot do this"

// The sentence each command ends with when the server refuses it for want of
// the person's tap.
const (
	passwordsAgentTapSentence            = "Letting the agent use an item" + passwordsTapPlace + ", but turning it off works here."
	passwordsChangePassphraseTapSentence = "Changing the passphrase" + passwordsTapPlace + "."
	passwordsNewRecoveryKeyTapSentence   = "Replacing the recovery key" + passwordsTapPlace + "."
	passwordsEraseTapSentence            = "Erasing Passwords" + passwordsTapPlace + "."
	passwordsPurgeTapSentence            = "Removing an item for good" + passwordsTapPlace + ", but moving it to recently deleted works here."
	passwordsRestoreTapSentence          = "Bringing an item back from recently deleted" + passwordsTapPlace + "."
	passwordsVersionsTapSentence         = "Earlier versions of an item (listing them, reading one and restoring one)" + passwordsTapPlace + ": open the item and choose Earlier versions."
	passwordsShareTapSentence            = "Sharing with someone new" + passwordsTapPlace + ", but taking someone away works here."
)

// passwordsRestoreWords says where a deleted item is brought back. The command
// line is refused that without the person's tap, so deleting and listing say
// the same thing.
const passwordsRestoreWords = "restore it on the Passwords page of the dashboard or in the TeaNode phone app (Recently deleted) within 30 days"

// clipboardClearSeconds is how long a copied secret stays on the clipboard
// before the command clears it, the way pass does.
const clipboardClearSeconds = 45

// NewCommand is `teanode passwords`: logins, cards and notes that are
// encrypted on your devices, so that this server only ever keeps what it cannot
// read. The passphrase and the keys it opens never leave this computer.
func NewCommand() *cli.Command {
	return &cli.Command{
		Name:  "passwords",
		Usage: "your logins, cards and notes, encrypted on your devices",
		Description: "Passwords keeps logins (with one-time codes and passkeys), cards and notes. They\n" +
			"are encrypted before they leave this computer, and opened here with a passphrase\n" +
			"that is not your sign-in password; the server, whoever runs it and a copy of its\n" +
			"database see only encrypted data, except for an item you let the agent use.\n" +
			"'teanode passwords unlock' asks for the passphrase and keeps the opened keys in a\n" +
			"file only you can read, in $XDG_RUNTIME_DIR, until the lock time passes, at most\n" +
			"8 hours, or 'teanode passwords lock' removes them, as gpg-agent keeps a\n" +
			"passphrase. A computer with no $XDG_RUNTIME_DIR does not unlock; there, each\n" +
			"command asks.\n" +
			"The passphrase is never an argument or an environment variable; scripts pass it\n" +
			"on standard input with --passphrase-stdin. An item is named by its name, a word\n" +
			"in its name, site or user name, or its id from 'teanode passwords list'.\n\n" +
			"  teanode passwords unlock\n" +
			"  teanode passwords list\n" +
			"  teanode passwords copy example.com\n" +
			"  teanode passwords copy example.com --code\n" +
			"  teanode passwords add example.com --user-name ada@example.com --generate\n" +
			"  teanode passwords import pass --dry-run",
		Commands: []*cli.Command{
			{
				Name:  "setup",
				Usage: "set Passwords up with a passphrase, and make the recovery key",
				Description: "Asks for a new passphrase twice (at least 12 characters), makes the keys on this\n" +
					"computer, sends only encrypted keys to the server, and prints the recovery key\n" +
					"once. Keep the recovery key somewhere safe: it and the passphrase are the only\n" +
					"ways to open your passwords, and if both are lost the only way out is to erase\n" +
					"Passwords and start again. The server asks for your tap to set up, which a command\n" +
					"line cannot give, and it is asked before the passphrase is: if it refuses, set up\n" +
					"on the Passwords page of the dashboard or in the TeaNode phone app, then 'teanode\n" +
					"passwords unlock' here.",
				Flags:  []cli.Flag{cmd.JSONFlag(), passphraseFlag()},
				Action: runPasswordsSetup,
			},
			{
				Name:  "unlock",
				Usage: "open Passwords and keep it open for the lock time",
				Description: "Asks for the passphrase (or, with --recovery-key, the recovery key), checks it\n" +
					"with the server, and keeps the opened keys in a file only you can read, named for\n" +
					"the profile, until the lock time you chose in 'teanode passwords settings' passes\n" +
					"(but at most 8 hours) or 'teanode passwords lock' removes it. The file is in\n" +
					"$XDG_RUNTIME_DIR, a directory of your login that is emptied at logout. A computer\n" +
					"with none (macOS, some Linux sessions) refuses to unlock, because the keys are not\n" +
					"encrypted and would sit on a disk and in backups; there each command asks for the\n" +
					"passphrase (--passphrase-stdin for scripts). A file anybody else could read or\n" +
					"change is refused. The keys in it are not encrypted: anyone who can read your\n" +
					"files while it exists can open your passwords.",
				Flags:  []cli.Flag{cmd.JSONFlag(), passphraseFlag(), &cli.BoolFlag{Name: "recovery-key", Usage: "unlock with the recovery key instead of the passphrase"}},
				Action: runPasswordsUnlock,
			},
			{Name: "lock", Usage: "forget the keys that unlock kept", Flags: []cli.Flag{cmd.JSONFlag()}, Action: runPasswordsLock},
			{
				Name:      "list",
				Usage:     "your items: name, kind, user name, first site, folder",
				ArgsUsage: "[search]",
				Description: "With a word, only the items with it in their name, site or user name. The last\n" +
					"column marks the items you share (shared), the ones shared with you (shared by\n" +
					"their owner) and the ones your agent may use (agent). Nothing secret is listed.",
				Flags: []cli.Flag{
					cmd.JSONFlag(), passphraseFlag(),
					&cli.StringFlag{Name: "kind", Usage: "only login, card or note"},
					&cli.StringFlag{Name: "folder", Usage: "only this folder"},
					&cli.BoolFlag{Name: "deleted", Usage: "list the recently deleted items instead, which the dashboard or the TeaNode phone app brings back within 30 days"},
				},
				Action: runPasswordsList,
			},
			{
				Name:      "show",
				Usage:     "one item, with its secrets hidden",
				ArgsUsage: "<item>",
				Description: "A password, a card number and security code, and a note's text are hidden\n" +
					"unless --reveal. A one-time code is shown, with the seconds it has left.",
				Flags:  []cli.Flag{cmd.JSONFlag(), passphraseFlag(), &cli.BoolFlag{Name: "reveal", Usage: "show the secrets too"}},
				Action: runPasswordsShow,
			},
			{
				Name:      "copy",
				Usage:     "copy a password, code or other secret to the clipboard",
				ArgsUsage: "<item>",
				Description: "Copies a login's password, a card's number or a note's text, or with --code the\n" +
					"login's one-time code, with --user-name its user name, with --number a card's\n" +
					"number, with --security-code a card's security code. The clipboard is cleared after 45 seconds, which keeps the\n" +
					"command running, or at once on Ctrl-C; --clear-after 0 leaves it. It is cleared\n" +
					"only if it still holds the secret (read back with wl-paste, xclip, xsel or\n" +
					"pbpaste), so something you copied since is not lost. With no clipboard program\n" +
					"on this computer (wl-copy, xclip, xsel, pbcopy) it warns and prints the value\n" +
					"instead.",
				Flags: []cli.Flag{
					passphraseFlag(),
					&cli.BoolFlag{Name: "code", Usage: "the one-time code"},
					&cli.BoolFlag{Name: "user-name", Usage: "the user name"},
					&cli.BoolFlag{Name: "number", Usage: "a card's number"},
					&cli.BoolFlag{Name: "security-code", Usage: "a card's security code"},
					&cli.IntFlag{Name: "clear-after", Usage: "seconds before the clipboard is cleared; 0 never", Value: clipboardClearSeconds},
				},
				Action: runPasswordsCopy,
			},
			{
				Name:      "add",
				Usage:     "add a login, card or note",
				ArgsUsage: "[name]",
				Description: "A login by default; --kind card or --kind note for the others. A password is\n" +
					"typed at a prompt when you do not give --password, --password-stdin (the line\n" +
					"after the passphrase) or --generate; --password is in your shell history and in\n" +
					"the process list while the command runs. The same goes for --one-time-code, whose\n" +
					"secret other programs on this computer can see in the process list; use\n" +
					"--one-time-code-stdin (the line after the password) instead. A card's number and\n" +
					"security code are typed at a prompt, or given with --number-stdin and\n" +
					"--security-code-stdin (the lines after the passphrase); --number, --security-code,\n" +
					"--notes and --text are in the process list too.\n\n" +
					"  teanode passwords add example.com --user-name ada@example.com --site https://example.com --generate\n" +
					"  teanode passwords add \"Spare key\" --kind note --text \"under the blue pot\"",
				Flags:  append([]cli.Flag{cmd.JSONFlag(), passphraseFlag(), &cli.StringFlag{Name: "kind", Usage: "login, card or note", Value: "login"}}, passwordsFieldFlags()...),
				Action: runPasswordsAdd,
			},
			{
				Name:      "edit",
				Usage:     "change an item you own",
				ArgsUsage: "<item>",
				Description: "Changes only the fields you give. The change is based on the revision it read,\n" +
					"so one made on another device in between is refused instead of overwritten; run\n" +
					"the command again. --site replaces the sites, --add-site adds one. A shared\n" +
					"item can only be changed by its owner.",
				Flags: append(append([]cli.Flag{cmd.JSONFlag(), passphraseFlag()}, passwordsFieldFlags()...),
					&cli.StringSliceFlag{Name: "add-site", Usage: "add a site to a login"}),
				Action: runPasswordsEdit,
			},
			{
				Name:      "delete",
				Usage:     "move an item to recently deleted, or remove it for good",
				ArgsUsage: "<item>",
				Description: "Moves the item to recently deleted, where the Passwords page of the dashboard or\n" +
					"the TeaNode phone app brings it back for 30 days (a command line cannot). With\n" +
					"--forever, an item that is already deleted is removed at once, with its old\n" +
					"versions, instead of after 30 days. That is done on the\n" +
					"Passwords page of the dashboard or in the TeaNode phone app; a command line cannot do\n" +
					"this, and says so before it asks for the passphrase.",
				Flags: []cli.Flag{cmd.JSONFlag(), passphraseFlag(), cmd.ForceFlag(),
					&cli.BoolFlag{Name: "forever", Usage: "remove an item that is already deleted for good, which needs your tap in the dashboard or the TeaNode phone app"}},
				Action: runPasswordsDelete,
			},
			{Name: "versions", Usage: "earlier versions of an item (needs your tap: done in the dashboard or the TeaNode phone app)", ArgsUsage: "<item>", Flags: []cli.Flag{cmd.JSONFlag(), passphraseFlag()}, Action: runPasswordsVersions},
			{Name: "restore", Usage: "bring back an item deleted in the last 30 days (needs your tap: done in the dashboard or the TeaNode phone app)", ArgsUsage: "<item>", Flags: []cli.Flag{cmd.JSONFlag(), passphraseFlag()}, Action: runPasswordsRestore},
			{
				Name:      "share",
				Usage:     "share an item with a person or a circle",
				ArgsUsage: "<item> <username|circle>",
				Description: "Seals the item's key for each person it newly reaches, with the public key they\n" +
					"set up, and asks nothing about it. The first key this computer sees for a person\n" +
					"is recorded (in a file in the configuration directory) and printed as one line;\n" +
					"when the server later gives another key for the same person, that key is used and\n" +
					"one line says their key changed, which means they set Passwords up again or a\n" +
					"server put a key of its own in their place. Then compare safety codes with them\n" +
					"(in person, or on a call you trust): ask them to open Passwords settings on their\n" +
					"own device and read you their safety code ('teanode passwords code' prints yours).\n" +
					"The item's own sealed record of who may have it is updated first, and a key is\n" +
					"sealed only for somebody that record reaches, never for somebody the server alone\n" +
					"says is a recipient. A person who has not set Passwords up yet waits, and\n" +
					"'teanode passwords share --waiting' seals for them once they have. People who\n" +
					"already have the item keep the key they have. The people it reaches can use the\n" +
					"item; only you change it. Adding somebody new is done on the Passwords page of the\n" +
					"dashboard or in the TeaNode phone app; a command line cannot do this, and says so before\n" +
					"it asks for anything. Taking somebody away works here.",
				Flags: []cli.Flag{
					cmd.JSONFlag(), passphraseFlag(),
					&cli.BoolFlag{Name: "waiting", Usage: "instead, seal your items for the people who have set Passwords up since you shared them"},
				},
				Action: runPasswordsShare,
			},
			{
				Name:      "trust",
				Usage:     "mark a person's key as compared, after comparing safety codes with them",
				ArgsUsage: "<username> [safety code]",
				Description: "Optional: sharing never waits for it. Reads the person's current Passwords public\n" +
					"key from the server, works out its safety code, and marks the key as compared\n" +
					"only if the code you give matches it (spaces are optional; it is 32 digits).\n" +
					"Otherwise it refuses and records nothing, and does not tell you the code it\n" +
					"expected. It refuses too when the server answers with another person than the\n" +
					"user name you typed. The code must come from the person (in person or on a call\n" +
					"you trust, read off their own screen in Passwords settings, or from their\n" +
					"'teanode passwords code'), not from this computer, or it proves nothing.\n" +
					"--code-stdin reads the code from a line of standard input so it is not in the\n" +
					"process list.\n\n" +
					"  teanode passwords trust ben 0412 9930 0007 5121 8800 3341 0562 7719\n" +
					"  echo 04129930000751218800334105627719 | teanode passwords trust ben --code-stdin",
				Flags:  []cli.Flag{cmd.JSONFlag(), &cli.BoolFlag{Name: "code-stdin", Usage: "read the safety code from a line of standard input"}},
				Action: runPasswordsTrust,
			},
			{
				Name:      "rekey",
				Usage:     "give an item you own a new key",
				ArgsUsage: "<item>",
				Description: "Makes a new key for the item and seals its fields and the key again, so that\n" +
					"a copy of the old key, held by somebody who is no longer shared with or by a\n" +
					"copy of the database, opens nothing saved from now on. The new key is sealed for\n" +
					"each person your own record of the item still reaches, and for the agent only if\n" +
					"you let it use the item. 'list' and 'show' say when an item needs this; 'edit',\n" +
					"'share' and 'agent on' do it first on such an item, but only for people your\n" +
					"computer last saw holding a key for it (and the agent only if it held a copy); this\n" +
					"command, which you run on purpose, seals for everyone your record reaches. An item\n" +
					"whose record of who may have it was not signed by your devices,\n" +
					"or is an old one the server showed again, is left alone: set it again with 'unshare'\n" +
					"and then 'share'.\n\n" +
					"Before it seals anything it says who gets the new key (the people your record\n" +
					"reaches, and whether the agent gets a copy) and asks you to type yes; without a\n" +
					"terminal it refuses unless --yes is given. 'list' and 'show' name the same people.",
				Flags:  []cli.Flag{cmd.JSONFlag(), passphraseFlag(), &cli.BoolFlag{Name: "yes", Usage: "do not ask before sealing the new key for the people named (needed without a terminal)"}},
				Action: runPasswordsRekey,
			},
			{
				Name:  "code",
				Usage: "your own safety code, for the people who share with you to compare",
				Description: "Prints the safety code of your own key, worked out on this computer from the key\n" +
					"pair that unlocking opened and from nothing else, not from your user id or anything\n" +
					"the server reports. The people you share with can compare it with the one their\n" +
					"device shows for you (in person or on a call you trust).",
				Flags:  []cli.Flag{cmd.JSONFlag(), passphraseFlag()},
				Action: runPasswordsCode,
			},
			{
				Name:      "unshare",
				Usage:     "stop sharing an item with a person or a circle",
				ArgsUsage: "<item> [username|circle]",
				Description: "With no person or circle it stops sharing the item with everyone. It then gives\n" +
					"the item a new key (and seals a narrower record of who may have it inside the\n" +
					"item), so that the key the people you removed held opens nothing saved\n" +
					"later: the new key is sealed for each person who still has the item. If the new key\n" +
					"cannot be made the command says so, and running it again makes it.",
				Flags:  []cli.Flag{cmd.JSONFlag(), passphraseFlag()},
				Action: runPasswordsUnshare,
			},
			{
				Name:      "agent",
				Usage:     "let the agent use an item, or stop it",
				ArgsUsage: "on|off <item>",
				Description: "Seals the item's key for the server's agent key, so that the agent can sign in\n" +
					"with this login in its browser: TeaNode types the password, code or passkey in\n" +
					"only on the item's own sites and never shows it to the model. A note the agent\n" +
					"may use is read by the model. Off for every item until you turn it on. A card\n" +
					"cannot be used by the agent, and only the owner can turn it on. Turning it on is\n" +
					"done on the Passwords page of the dashboard or in the TeaNode phone app; a command line\n" +
					"cannot do this, and says so before it asks for anything. Turning it off works\n" +
					"here, and gives the item a new key so that a copy of the old key the agent\n" +
					"could open (in a copy of the database, say) opens nothing saved later; the new\n" +
					"key is sealed again for the people it is shared with.",
				Flags:  []cli.Flag{cmd.JSONFlag(), passphraseFlag(), cmd.ForceFlag()},
				Action: runPasswordsAgent,
			},
			{
				Name:  "generate",
				Usage: "make a random password",
				Flags: []cli.Flag{
					&cli.IntFlag{Name: "length", Usage: "characters, 8 to 128", Value: generatedPasswordLengthUsual},
					&cli.BoolFlag{Name: "no-symbols", Usage: "letters and digits only"},
				},
				Action: runPasswordsGenerate,
			},
			{
				Name:  "settings",
				Usage: "whether Passwords is set up, and the lock time",
				Description: "Shows whether Passwords is set up, how many items it holds, and whether this\n" +
					"computer is unlocked. --lock-after-minutes sets how long unlocking lasts, from 1\n" +
					"minute to 7 days (10080), on every device.",
				Flags:  []cli.Flag{cmd.JSONFlag(), &cli.IntFlag{Name: "lock-after-minutes", Usage: "how long a device stays unlocked, 1 to 10080"}},
				Action: runPasswordsSettings,
			},
			{
				Name:  "change-passphrase",
				Usage: "change the passphrase",
				Description: "Asks for the current passphrase (or, with --recovery-key, the recovery key if you\n" +
					"forgot it) and then the new one twice; with --passphrase-stdin, the first line is\n" +
					"the current one and the second the new one. A new passphrase has at least 12\n" +
					"characters. The old passphrase no longer opens Passwords on this server. It does\n" +
					"not make a new account key and your items are not re-encrypted: only the key that\n" +
					"opens them is sealed again, so a copy of the database from before still opens\n" +
					"with the old passphrase. Done on the Passwords page of the dashboard or in the\n" +
					"TeaNode phone app; a command line cannot do this, and says so before it asks for\n" +
					"anything.",
				Flags:  []cli.Flag{cmd.JSONFlag(), passphraseFlag(), &cli.BoolFlag{Name: "recovery-key", Usage: "prove it with the recovery key instead of the current passphrase"}},
				Action: runPasswordsChangePassphrase,
			},
			{
				Name:  "new-recovery-key",
				Usage: "make a new recovery key, which replaces the old one",
				Description: "Asks for the passphrase, makes a new recovery key and prints it once. The old\n" +
					"one no longer opens Passwords on this server. It does not make a new account key,\n" +
					"so a copy of the database from before still opens with the old recovery key.\n" +
					"Done on the Passwords page of the dashboard or in the TeaNode phone app; a command line\n" +
					"cannot do this, and says so before it asks for anything.",
				Flags:  []cli.Flag{cmd.JSONFlag(), passphraseFlag()},
				Action: runPasswordsNewRecoveryKey,
			},
			{
				Name:  "import",
				Usage: "bring in logins from pass or a CSV export",
				Commands: []*cli.Command{
					{
						Name:  "pass",
						Usage: "import a pass (password-store) directory",
						Description: "Walks the store, decrypts each .gpg file with the gpg on this computer (one\n" +
							"process per file, so gpg asks for its own passphrase as pass does), and saves a\n" +
							"login for each: the first line is the password; login:, user:, username: and\n" +
							"email: lines are the user name, url: lines are sites, an otpauth:// line is the\n" +
							"one-time code and the rest is notes. The path is the folder and name. An item\n" +
							"with the same name, folder, first site, user name and password as one you\n" +
							"already have is skipped and named, so running it again adds nothing. It prints\n" +
							"counts and names, never a secret.",
						Flags: []cli.Flag{
							cmd.JSONFlag(), passphraseFlag(),
							&cli.StringFlag{Name: "store", Usage: "the password store; $PASSWORD_STORE_DIR or ~/.password-store by default"},
							&cli.BoolFlag{Name: "dry-run", Usage: "say what would be imported, and save nothing"},
						},
						Action: runPasswordsImportPass,
					},
					{
						Name:      "csv",
						Usage:     "import a CSV export from Chrome, Apple Passwords or Bitwarden",
						ArgsUsage: "<file>",
						Description: "The manager is found from the header row. An item you already have (same name,\n" +
							"folder, first site, user name and password) is skipped and named. Cards and\n" +
							"identities in a Bitwarden export are left out and named. A file of passwords is\n" +
							"as secret as the passwords: delete it afterwards. '-' reads standard input.",
						Flags: []cli.Flag{
							cmd.JSONFlag(), passphraseFlag(),
							&cli.BoolFlag{Name: "dry-run", Usage: "say what would be imported, and save nothing"},
						},
						Action: runPasswordsImportCsv,
					},
				},
			},
			{
				Name:      "export",
				Usage:     "write your items to a file, unencrypted",
				ArgsUsage: "[file]",
				Description: "Writes the items you own, in the clear, as JSON (everything, passkeys and cards\n" +
					"included) or as a Bitwarden-style CSV (logins and notes). The file is readable by\n" +
					"you only, an existing file is not overwritten, and the command asks first. Anybody\n" +
					"who gets the file has your passwords: delete it when you are done. The CSV is for\n" +
					"importing into another password manager, which needs every value exactly as it\n" +
					"is, so a value that starts with = + - or @ is written as it is: do not open the\n" +
					"file in a spreadsheet, which would run such a value as a formula.\n\n" +
					"With no file the export is written to passwords-export-<time>.json (or .csv) in\n" +
					"this directory. Keep that name: the file tool of the agent's computer program\n" +
					"refuses to read a file named passwords-export-*, and a file that begins as an\n" +
					"export does; a file named otherwise has only the second protection.",
				Flags: []cli.Flag{
					cmd.JSONFlag(), passphraseFlag(), cmd.ForceFlag(),
					&cli.StringFlag{Name: "format", Usage: "json or csv; by the file's ending, json otherwise"},
				},
				Action: runPasswordsExport,
			},
			{
				Name:  "erase",
				Usage: "erase Passwords: every item, share and key",
				Description: "Deletes your setup, every item, its shares and keys, for you and for the people\n" +
					"you share with. This cannot be undone. If you have lost both your passphrase and\n" +
					"your recovery key it is the only way to start again. Done on the Passwords page\n" +
					"of the dashboard or in the TeaNode phone app; a command line cannot do this, and says\n" +
					"so before it asks you to confirm.",
				Flags:  []cli.Flag{cmd.JSONFlag(), cmd.ForceFlag()},
				Action: runPasswordsErase,
			},
		},
	}
}

// passwordsFieldFlags are the flags that give the fields of an item, for add
// and edit. Each belongs to some kinds of item (passwordsFlagKinds).
func passwordsFieldFlags() []cli.Flag {
	return []cli.Flag{
		&cli.StringFlag{Name: "name", Usage: "the item's name"},
		&cli.StringFlag{Name: "folder", Usage: "the folder it is in"},
		&cli.StringFlag{Name: "user-name", Usage: "a login's user name"},
		&cli.StringFlag{Name: "password", Usage: "a login's password; shows in your shell history, prefer --password-stdin, --generate or the prompt"},
		&cli.BoolFlag{Name: "password-stdin", Usage: "read the login's password from a line of standard input, after the passphrase"},
		&cli.BoolFlag{Name: "generate", Usage: "make the login's password at random"},
		&cli.IntFlag{Name: "length", Usage: "characters of a generated password, 8 to 128", Value: generatedPasswordLengthUsual},
		&cli.BoolFlag{Name: "no-symbols", Usage: "a generated password has letters and digits only"},
		&cli.StringSliceFlag{Name: "site", Usage: "a login's site, such as https://example.com; repeat it for more"},
		&cli.StringFlag{Name: "one-time-code", Usage: "a login's one-time code: an otpauth:// address, or its base32 secret; other programs on this computer can see it in the process list, prefer --one-time-code-stdin"},
		&cli.BoolFlag{Name: "one-time-code-stdin", Usage: "read the login's one-time code (an otpauth:// address or a base32 secret) from a line of standard input, after the passphrase and the password"},
		&cli.StringFlag{Name: "notes", Usage: "a login's or card's notes; other programs on this computer can see them in the process list while the command runs"},
		&cli.StringFlag{Name: "cardholder-name", Usage: "a card's holder"},
		&cli.StringFlag{Name: "number", Usage: "a card's number; other programs on this computer can see it in the process list, prefer --number-stdin or the prompt it is typed at when left out"},
		&cli.BoolFlag{Name: "number-stdin", Usage: "read the card's number from a line of standard input, after the passphrase"},
		&cli.StringFlag{Name: "expiry-month", Usage: "a card's expiry month, as printed"},
		&cli.StringFlag{Name: "expiry-year", Usage: "a card's expiry year, as printed"},
		&cli.StringFlag{Name: "security-code", Usage: "a card's security code; other programs on this computer can see it in the process list, prefer --security-code-stdin or the prompt it is typed at when left out"},
		&cli.BoolFlag{Name: "security-code-stdin", Usage: "read the card's security code from a line of standard input, after the passphrase and the number"},
		&cli.StringFlag{Name: "brand", Usage: "a card's brand"},
		&cli.StringFlag{Name: "text", Usage: "a note's text; other programs on this computer can see it in the process list, prefer --text-stdin"},
		&cli.BoolFlag{Name: "text-stdin", Usage: "read the note's text from standard input, to its end, after the passphrase"},
	}
}

// passwordsFlagKinds are the kinds of item a field flag is for. A flag not
// listed is for every kind.
var passwordsFlagKinds = map[string][]passwords.ItemKind{
	"user-name":           {passwords.ItemKindLogin},
	"password":            {passwords.ItemKindLogin},
	"password-stdin":      {passwords.ItemKindLogin},
	"generate":            {passwords.ItemKindLogin},
	"length":              {passwords.ItemKindLogin},
	"no-symbols":          {passwords.ItemKindLogin},
	"site":                {passwords.ItemKindLogin},
	"add-site":            {passwords.ItemKindLogin},
	"one-time-code":       {passwords.ItemKindLogin},
	"one-time-code-stdin": {passwords.ItemKindLogin},
	"notes":               {passwords.ItemKindLogin, passwords.ItemKindCard},
	"cardholder-name":     {passwords.ItemKindCard},
	"number":              {passwords.ItemKindCard},
	"number-stdin":        {passwords.ItemKindCard},
	"expiry-month":        {passwords.ItemKindCard},
	"expiry-year":         {passwords.ItemKindCard},
	"security-code":       {passwords.ItemKindCard},
	"security-code-stdin": {passwords.ItemKindCard},
	"brand":               {passwords.ItemKindCard},
	"text":                {passwords.ItemKindNote},
	"text-stdin":          {passwords.ItemKindNote},
}

// checkFlagsForKind refuses a field flag that the kind of item has no field
// for, so that --user-name on a note is an error and not a silent nothing.
func checkFlagsForKind(command *cli.Command, kind passwords.ItemKind) error {
	for _, flag := range sortedKeys(passwordsFlagKinds) {
		kinds := passwordsFlagKinds[flag]
		if !command.IsSet(flag) {
			continue
		}
		isForKind := false
		for _, each := range kinds {
			isForKind = isForKind || each == kind
		}
		if !isForKind {
			return cmd.Usage(fmt.Sprintf("--%s is not a field of a %s", flag, kind))
		}
	}
	return nil
}

// tapRequiredError is the one sentence a command prints when the server
// refuses it for want of the person's tap. The server's own refusal stays
// wrapped, so client.IsTapRequired still recognizes it, but it is not printed:
// it says the same thing as the sentence.
type tapRequiredError struct {
	sentence string
	err      error
}

func (self *tapRequiredError) Error() string {
	return self.sentence
}

func (self *tapRequiredError) Unwrap() error {
	return self.err
}

// passwordsSentenceError is an error that is one whole sentence for the person,
// with its capital letter and full stop.
type passwordsSentenceError string

func (self passwordsSentenceError) Error() string {
	return string(self)
}

// describeTapRequired replaces an error that says only the person's tap may do
// this with the sentence for the command that was refused.
func describeTapRequired(err error, sentence string) error {
	if client.IsTapRequired(err) {
		return cmd.NewDescribedError(&tapRequiredError{sentence: sentence, err: err})
	}
	return err
}

// readStandardInputToEnd reads what is left of standard input, for a note's
// text.
func readStandardInputToEnd(command *cli.Command) (string, error) {
	text, err := io.ReadAll(passwordsInput(command))
	if err != nil {
		return "", fmt.Errorf("cannot read from standard input: %w", err)
	}
	return strings.TrimRight(string(text), "\r\n"), nil
}

// openPasswordsForCommand connects and opens Passwords, the unlock a previous
// command kept or a passphrase asked for.
func openPasswordsForCommand(ctx context.Context, command *cli.Command) (*passwordsSession, error) {
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return nil, err
	}
	session, err := openPasswords(ctx, command, connection)
	if err != nil {
		return nil, cmd.Describe(command, err)
	}
	return session, nil
}

// lockAfterDuration is how long the server says a device stays unlocked.
func lockAfterDuration(setup *client.PasswordsSetupView) time.Duration {
	minutes := setup.LockAfterMinutes
	if minutes < models.PasswordsLockAfterMinutesLeast {
		minutes = models.PasswordsLockAfterMinutesDefault
	}
	return time.Duration(minutes) * time.Minute
}

func runPasswordsSetup(ctx context.Context, command *cli.Command) error {
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	current, err := client.ReadPasswordsSetup(ctx, connection)
	if err != nil {
		return cmd.Describe(command, err)
	}
	if current != nil && current.IsSetUp {
		return errors.New("you have already set Passwords up; 'teanode passwords unlock' opens it. If you have lost both the passphrase and the recovery key, 'teanode passwords erase' is the only way to start again")
	}
	// Setting up needs a person's tap, which a command line cannot give. Find
	// that out before asking for a passphrase that would be typed for nothing.
	if err := client.CheckPasswordsSetUpAllowed(ctx, connection); err != nil {
		return passwordsSetupRefusal(command, err)
	}
	passphrase, err := readNewPassphrase(command, "New Passwords passphrase: ")
	if err != nil {
		return err
	}
	made, err := makePasswordsSetup(passphrase)
	if err != nil {
		return err
	}
	setup, err := client.SetUpPasswords(ctx, connection, made.Input)
	if err != nil {
		return passwordsSetupRefusal(command, err)
	}
	// The keys are open on this computer already; leave them open for the lock
	// time, as unlock would.
	expiresAt, unlockErr := writePasswordsUnlock(command, made.Keys, lockAfterDuration(setup))
	if command.Bool("json") {
		return cmd.PrintJSON(map[string]any{"isSetUp": true, "recoveryKey": made.RecoveryKey, "unlockedUntil": expiresAt})
	}
	fmt.Println("Passwords is set up.")
	fmt.Println()
	fmt.Println("Your recovery key. It is shown only once. Write it down or print it, and keep it")
	fmt.Println("somewhere safe, away from this computer:")
	fmt.Println()
	fmt.Println("    " + made.RecoveryKey)
	fmt.Println()
	fmt.Println("If you forget your passphrase, this key is the only other way to open your")
	fmt.Println("passwords. Anyone who has it can open them, and neither TeaNode nor whoever runs")
	fmt.Println("this server can recover them for you. If you lose both, the only way out is to")
	fmt.Println("erase Passwords and start again.")
	if unlockErr != nil {
		fmt.Fprintf(os.Stderr, "note: could not keep Passwords unlocked here: %s\n", errorprefix.ForPerson(unlockErr))
	}
	return nil
}

// refuseWithoutPasswordsTap asks the server, before anything is asked of the
// person, whether this connection is a person's own tap, which changing the
// passphrase, replacing the recovery key, erasing and letting the agent use an
// item need. It reuses the probe that setup sends (an empty setup, which
// changes nothing): the server checks the tap the same way for all of them. The
// refusal is the one sentence the command would end with anyway, so that nobody
// types a passphrase or confirms an erase for nothing.
func refuseWithoutPasswordsTap(ctx context.Context, command *cli.Command, connection *client.Client, sentence string) error {
	if err := client.CheckPasswordsSetUpAllowed(ctx, connection); err != nil {
		return describeTapRequired(cmd.Describe(command, err), sentence)
	}
	return nil
}

// passwordsSetupRefusal is the server's refusal of a setup, with where to go
// when it is for want of a tap.
func passwordsSetupRefusal(command *cli.Command, err error) error {
	return describeTapRequired(cmd.Describe(command, err), "Setting up Passwords"+passwordsTapPlace+"; once it is set up there, run 'teanode passwords unlock' here.")
}

// passwordsMade is what setup makes on this computer: what is sent, the keys
// it opens and the recovery key to show.
type passwordsMade struct {
	Input       *client.SetUpPasswordsInput
	Keys        *passwordsKeys
	RecoveryKey string
}

// makePasswordsSetup makes the account key, the key pair and the recovery key,
// and seals the account key under the passphrase and under the recovery key.
func makePasswordsSetup(passphrase string) (*passwordsMade, error) {
	accountKey, err := passwords.NewKey()
	if err != nil {
		return nil, err
	}
	salt, err := passwords.NewSalt()
	if err != nil {
		return nil, err
	}
	passphraseKey, err := derivePassphraseKey(passphrase, salt, passwords.DefaultIterationCount)
	if err != nil {
		return nil, err
	}
	accountKeyByPassphrase, passphraseProofHash, err := sealAccountKeyUnder(accountKey, passphraseKey)
	if err != nil {
		return nil, err
	}
	recoveryKeyBytes, err := passwords.NewRecoveryKey()
	if err != nil {
		return nil, err
	}
	recoveryKey, err := passwords.FormatRecoveryKey(recoveryKeyBytes)
	if err != nil {
		return nil, err
	}
	accountKeyByRecoveryKey, recoveryKeyProofHash, err := sealAccountKeyUnder(accountKey, recoveryKeyBytes)
	if err != nil {
		return nil, err
	}
	keyPair, err := passwords.GenerateKeyPair()
	if err != nil {
		return nil, err
	}
	privateKeyByAccountKey, err := passwords.Seal(accountKey, keyPair.PrivateKey(), passwords.PrivateKeyData())
	if err != nil {
		return nil, err
	}
	return &passwordsMade{
		Input: &client.SetUpPasswordsInput{
			AccountKeyByPassphrase:   accountKeyByPassphrase,
			PassphraseSalt:           base64.StdEncoding.EncodeToString(salt),
			PassphraseIterationCount: passwords.DefaultIterationCount,
			PassphraseProofHash:      passphraseProofHash,
			AccountKeyByRecoveryKey:  accountKeyByRecoveryKey,
			RecoveryKeyProofHash:     recoveryKeyProofHash,
			PublicKey:                base64.StdEncoding.EncodeToString(keyPair.PublicKey()),
			PrivateKeyByAccountKey:   privateKeyByAccountKey.String(),
		},
		Keys:        &passwordsKeys{AccountKey: accountKey, KeyPair: keyPair},
		RecoveryKey: recoveryKey,
	}, nil
}

// sealAccountKeyUnder seals the account key with the wrap key made from a
// 32 byte secret, and gives the hash of the secret's proof, which is what the
// server stores to check it later.
func sealAccountKeyUnder(accountKey, secret []byte) (sealedAccountKey, proofHash string, err error) {
	wrapKey, err := passwords.WrapKey(secret)
	if err != nil {
		return "", "", err
	}
	proofKey, err := passwords.ProofKey(secret)
	if err != nil {
		return "", "", err
	}
	sealed, err := passwords.Seal(wrapKey, accountKey, passwords.AccountKeyData())
	if err != nil {
		return "", "", err
	}
	return sealed.String(), base64.StdEncoding.EncodeToString(passwords.ProofHash(proofKey)), nil
}

func runPasswordsUnlock(ctx context.Context, command *cli.Command) error {
	if err := refuseAgentCommand(); err != nil {
		return err
	}
	// Said before the passphrase is asked for, so nothing is typed for nothing.
	if passwordsRuntimeDirectory() == "" {
		return errPasswordsNoRuntimeDirectory
	}
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	setup, err := readSetUpPasswords(ctx, connection)
	if err != nil {
		return cmd.Describe(command, err)
	}
	var secret passwordsSecret
	if command.Bool("recovery-key") {
		secret.RecoveryKey, err = readRecoveryKey(command)
	} else {
		secret.Passphrase, err = readPassphrase(command)
	}
	if err != nil {
		return err
	}
	keys, err := unlockPasswords(ctx, connection, setup, secret)
	if err != nil {
		return cmd.Describe(command, err)
	}
	lockAfter := lockAfterDuration(setup)
	expiresAt, err := writePasswordsUnlock(command, keys, lockAfter)
	if err != nil {
		return err
	}
	if command.Bool("json") {
		return cmd.PrintJSON(map[string]any{"isUnlocked": true, "unlockedUntil": expiresAt})
	}
	fmt.Printf("unlocked until %s (%s); 'teanode passwords lock' locks it now\n", expiresAt.Format("15:04"), lockAfter)
	return nil
}

func runPasswordsLock(ctx context.Context, command *cli.Command) error {
	wasUnlocked, err := removePasswordsUnlock(command)
	if err != nil {
		return err
	}
	if command.Bool("json") {
		return cmd.PrintJSON(map[string]any{"isUnlocked": false, "wasUnlocked": wasUnlocked})
	}
	if wasUnlocked {
		fmt.Println("locked")
	} else {
		fmt.Println("it was not unlocked here")
	}
	return nil
}

// passwordsItemSummary is an item as list and show tell it, without a secret.
type passwordsItemSummary struct {
	ID              string   `json:"id"`
	ItemKind        string   `json:"itemKind"`
	Name            string   `json:"name"`
	UserName        string   `json:"userName"`
	Sites           []string `json:"sites"`
	Folder          string   `json:"folder"`
	IsShared        bool     `json:"isShared"`
	IsSharedWithMe  bool     `json:"isSharedWithMe"`
	OwnerName       string   `json:"ownerName"`
	IsUsableByAgent bool     `json:"isUsableByAgent"`
	NeedsNewKey     bool     `json:"needsNewKey"`

	// HasLostAgentCopy is whether the owner's signed record lets the agent use
	// the item while the server has no copy of its key for the agent.
	HasLostAgentCopy bool       `json:"hasLostAgentCopy"`
	DeletedAt        *time.Time `json:"deletedAt"`
	Revision         int64      `json:"revision"`

	// SharingCheckVerdict is whether the owner's devices signed the record of
	// who may have the item: "checked", "notChecked" (missing, unsigned or
	// wrong, so it reaches nobody) or "changedBack" (an old record the server
	// showed again). Empty for an item shared with the person.
	SharingCheckVerdict string `json:"sharingCheckVerdict,omitempty"`
}

func summarizeItem(item *passwordsItem) passwordsItemSummary {
	sites := item.Sites()
	if sites == nil {
		sites = []string{}
	}
	return passwordsItemSummary{
		ID: item.View.ID, ItemKind: string(item.Kind), Name: item.Name(), UserName: item.UserName(), Sites: sites, Folder: item.Folder(),
		IsShared: len(item.View.Shares) > 0, IsSharedWithMe: item.View.IsSharedWithMe, OwnerName: item.View.OwnerName,
		// The agent uses an item only if the server says so and the owner's
		// own signed record says so too: the server's flag alone is not shown.
		IsUsableByAgent: item.View.IsUsableByAgent && item.isUsableByAgentBySealedAccess(),
		NeedsNewKey:     item.View.NeedsNewKey, HasLostAgentCopy: item.hasLostAgentCopy(), DeletedAt: item.View.DeletedAt, Revision: item.View.Revision,
		SharingCheckVerdict: item.sharingCheckVerdict(),
	}
}

// needsNewKeyWords tell what to run for an item the server marks as needing a
// new key.
func needsNewKeyWords(item *passwordsItem) string {
	words := "needs a new key: run teanode passwords rekey " + item.View.ID
	if item.IsOwner() && item.AccessCheck != accessCheckNotVerified && item.AccessCheck != accessCheckReplayed {
		words += " (" + item.rekeyPlan(item.rekeyAccessChange()).words() + ")"
	}
	return words
}

// lostAgentCopyWords tell what to run for an item the owner's record lets the
// agent use but whose agent copy the server no longer has.
func lostAgentCopyWords(item *passwordsItem) string {
	words := "the agent has no copy of its key: run teanode passwords rekey " + item.View.ID
	if item.AccessCheck != accessCheckNotVerified && item.AccessCheck != accessCheckReplayed {
		words += " (" + item.rekeyPlan(item.rekeyAccessChange()).words() + ")"
	}
	return words
}

// itemMarkers are the short words that go after an item in a list.
func itemMarkers(summary passwordsItemSummary) string {
	var markers []string
	if summary.IsSharedWithMe {
		markers = append(markers, "shared by "+cmd.ForTableCell(summary.OwnerName))
	} else if summary.IsShared {
		markers = append(markers, "shared")
	}
	if summary.IsUsableByAgent {
		markers = append(markers, "agent")
	}
	if summary.NeedsNewKey {
		markers = append(markers, "needs a new key")
	}
	if summary.HasLostAgentCopy {
		markers = append(markers, "agent copy lost")
	}
	switch summary.SharingCheckVerdict {
	case "notChecked":
		markers = append(markers, "sharing not checked")
	case "changedBack":
		markers = append(markers, "sharing changed back by the server")
	}
	if summary.DeletedAt != nil {
		markers = append(markers, "deleted "+summary.DeletedAt.In(time.Local).Format(time.DateOnly))
	}
	return strings.Join(markers, ", ")
}

func runPasswordsList(ctx context.Context, command *cli.Command) error {
	if command.Args().Len() > 1 {
		return cmd.Usage("usage: teanode passwords list [search]")
	}
	if kind := command.String("kind"); kind != "" && !passwords.ItemKind(kind).IsValid() {
		return cmd.Usage("--kind is login, card or note")
	}
	session, err := openPasswordsForCommand(ctx, command)
	if err != nil {
		return err
	}
	items, err := session.loadItems(command.Bool("deleted"))
	if err != nil {
		return cmd.Describe(command, err)
	}
	search := strings.ToLower(strings.TrimSpace(command.Args().First()))
	summaries := []passwordsItemSummary{}
	var shownItems []*passwordsItem
	for _, item := range items {
		if command.Bool("deleted") != (item.View.DeletedAt != nil) {
			continue
		}
		if kind := command.String("kind"); kind != "" && string(item.Kind) != kind {
			continue
		}
		if folder := command.String("folder"); folder != "" && !strings.EqualFold(item.Folder(), folder) {
			continue
		}
		if search != "" && len(searchMatches([]*passwordsItem{item}, search)) == 0 {
			continue
		}
		summaries = append(summaries, summarizeItem(item))
		shownItems = append(shownItems, item)
	}
	if command.Bool("json") {
		return cmd.PrintJSON(summaries)
	}
	if len(summaries) == 0 {
		fmt.Println("no items")
		return nil
	}
	rows := make([][]string, 0, len(summaries))
	for _, summary := range summaries {
		site := ""
		if len(summary.Sites) > 0 {
			site = summary.Sites[0]
		}
		rows = append(rows, []string{summary.Name, summary.ItemKind, summary.UserName, site, summary.Folder, itemMarkers(summary), summary.ID})
	}
	if err := cmd.PrintTable([]string{"name", "kind", "user name", "site", "folder", "", "id"}, rows); err != nil {
		return err
	}
	for index, summary := range summaries {
		if summary.NeedsNewKey {
			fmt.Printf("%s: %s\n", cmd.ForTerminal(summary.Name), needsNewKeyWords(shownItems[index]))
		}
		if summary.HasLostAgentCopy {
			fmt.Printf("%s: %s\n", cmd.ForTerminal(summary.Name), lostAgentCopyWords(shownItems[index]))
		}
		if words := shownItems[index].sharingCheckWords(); words != "" {
			fmt.Printf("%s: %s\n", cmd.ForTerminal(summary.Name), words)
		}
	}
	return nil
}

// searchMatches are the items with the word in their name, user name or sites.
func searchMatches(items []*passwordsItem, lowered string) []*passwordsItem {
	var matches []*passwordsItem
	for _, item := range items {
		isMatch := strings.Contains(strings.ToLower(item.Name()), lowered) || strings.Contains(strings.ToLower(item.UserName()), lowered)
		for _, site := range item.Sites() {
			isMatch = isMatch || strings.Contains(strings.ToLower(site), lowered)
		}
		if isMatch {
			matches = append(matches, item)
		}
	}
	return matches
}

// itemFindingArgument is the one argument that names an item.
func itemFindingArgument(command *cli.Command, usageLine string) (string, error) {
	if command.Args().Len() != 1 {
		return "", cmd.Usage(usageLine)
	}
	return command.Args().First(), nil
}

// findOpenItem opens Passwords and picks the one item the person named.
func findOpenItem(ctx context.Context, command *cli.Command, typed string, includeDeleted bool) (*passwordsSession, *passwordsItem, error) {
	session, err := openPasswordsForCommand(ctx, command)
	if err != nil {
		return nil, nil, err
	}
	items, err := session.loadItems(includeDeleted)
	if err != nil {
		return nil, nil, cmd.Describe(command, err)
	}
	if includeDeleted {
		var deleted []*passwordsItem
		for _, item := range items {
			if item.View.DeletedAt != nil {
				deleted = append(deleted, item)
			}
		}
		items = deleted
	}
	item, err := findItem(items, typed)
	if err != nil {
		return nil, nil, err
	}
	return session, item, nil
}

// itemRow is one line of what show tells: its label, its key in JSON, its
// value, and whether the value is a secret that stays hidden without --reveal.
type itemRow struct {
	Label    string
	Key      string
	Value    string
	IsSecret bool
	// Hidden is what is printed instead of a secret that stays hidden.
	Hidden string
}

const hiddenSecretWords = "hidden; --reveal shows it"

// lastDigits is the last four characters of a card number.
func lastDigits(number string) string {
	number = strings.Join(strings.Fields(number), "")
	if len(number) > 4 {
		return number[len(number)-4:]
	}
	return number
}

func itemRows(item *passwordsItem, moment time.Time) []itemRow {
	var rows []itemRow
	switch {
	case item.Login != nil:
		login := item.Login
		rows = append(rows, itemRow{Label: "user name", Key: "userName", Value: login.UserName})
		rows = append(rows, itemRow{Label: "password", Key: "password", Value: login.Password, IsSecret: login.Password != "", Hidden: hiddenSecretWords})
		rows = append(rows, itemRow{Label: "sites", Key: "sites", Value: strings.Join(login.Sites, "\n")})
		if login.OneTimeCodeURI != "" {
			rows = append(rows, itemRow{Label: "one-time code", Key: "oneTimeCode", Value: oneTimeCodeWords(login.OneTimeCodeURI, moment)})
		}
		rows = append(rows, itemRow{Label: "notes", Key: "notes", Value: login.Notes})
		var passkeys []string
		for _, passkey := range login.Passkeys {
			passkeys = append(passkeys, strings.TrimSpace(passkey.RelyingPartyID+" "+passkey.UserName))
		}
		rows = append(rows, itemRow{Label: "passkeys", Key: "passkeys", Value: strings.Join(passkeys, "\n")})
	case item.Card != nil:
		card := item.Card
		rows = append(rows, itemRow{Label: "cardholder", Key: "cardholderName", Value: card.CardholderName})
		rows = append(rows, itemRow{Label: "number", Key: "number", Value: card.Number, IsSecret: card.Number != "", Hidden: "ending " + lastDigits(card.Number) + "; --reveal shows it"})
		expiry := ""
		if card.ExpiryMonth != "" || card.ExpiryYear != "" {
			expiry = card.ExpiryMonth + "/" + card.ExpiryYear
		}
		rows = append(rows, itemRow{Label: "expires", Key: "expiry", Value: expiry})
		rows = append(rows, itemRow{Label: "security code", Key: "securityCode", Value: card.SecurityCode, IsSecret: card.SecurityCode != "", Hidden: hiddenSecretWords})
		rows = append(rows, itemRow{Label: "brand", Key: "brand", Value: card.Brand})
		rows = append(rows, itemRow{Label: "notes", Key: "notes", Value: card.Notes})
	case item.Note != nil:
		rows = append(rows, itemRow{Label: "text", Key: "text", Value: item.Note.Text, IsSecret: item.Note.Text != "", Hidden: hiddenSecretWords})
	}
	return rows
}

// oneTimeCodeWords is a login's current code with the seconds it has left, or
// why there is none.
func oneTimeCodeWords(address string, moment time.Time) string {
	setting, err := passwords.ParseOneTimeCodeURI(address)
	if err != nil {
		return "not a usable one-time code address"
	}
	code, err := setting.CodeAt(moment)
	if err != nil {
		return "not a usable one-time code address"
	}
	return fmt.Sprintf("%s (%d s left)", code, setting.SecondsRemainingAt(moment))
}

func runPasswordsShow(ctx context.Context, command *cli.Command) error {
	typed, err := itemFindingArgument(command, "usage: teanode passwords show <item>")
	if err != nil {
		return err
	}
	_, item, err := findOpenItem(ctx, command, typed, false)
	if err != nil {
		return err
	}
	reveal := command.Bool("reveal")
	rows := itemRows(item, time.Now())
	summary := summarizeItem(item)
	if command.Bool("json") {
		fields := map[string]any{}
		hidden := []string{}
		for _, row := range rows {
			switch {
			case row.IsSecret && !reveal:
				hidden = append(hidden, row.Key)
			case row.Key == "sites" || row.Key == "passkeys":
				fields[row.Key] = splitLines(row.Value)
			default:
				fields[row.Key] = row.Value
			}
		}
		return cmd.PrintJSON(map[string]any{"item": summary, "fields": fields, "hiddenFields": hidden})
	}
	// The name and folder are one line each: a line break in them (an item
	// someone shared, say) is shown as its escape, so it cannot print a line
	// that reads as another field.
	header := [][2]string{
		{"name", cmd.ForTableCell(summary.Name)}, {"kind", summary.ItemKind}, {"id", summary.ID},
	}
	if summary.Folder != "" {
		header = append(header, [2]string{"folder", cmd.ForTableCell(summary.Folder)})
	}
	if markers := itemMarkers(summary); markers != "" {
		header = append(header, [2]string{"marks", markers})
	}
	if summary.NeedsNewKey {
		header = append(header, [2]string{"note", needsNewKeyWords(item)})
	}
	if words := item.sharingCheckWords(); words != "" {
		header = append(header, [2]string{"note", words})
	}
	fields := header
	for _, row := range rows {
		if row.Value == "" {
			continue
		}
		value := row.Value
		if row.IsSecret && !reveal {
			value = row.Hidden
		}
		lines := splitLines(value)
		for index, line := range lines {
			label := ""
			if index == 0 {
				label = row.Label
			}
			fields = append(fields, [2]string{label, line})
		}
	}
	return cmd.PrintFields(fields)
}

func splitLines(text string) []string {
	if text == "" {
		return []string{}
	}
	return strings.Split(text, "\n")
}

func runPasswordsCopy(ctx context.Context, command *cli.Command) error {
	typed, err := itemFindingArgument(command, "usage: teanode passwords copy <item> [--code|--user-name|--number|--security-code]")
	if err != nil {
		return err
	}
	selected := 0
	for _, flag := range []string{"code", "user-name", "number", "security-code"} {
		if command.Bool(flag) {
			selected++
		}
	}
	if selected > 1 {
		return cmd.Usage("copy one thing at a time: --code, --user-name, --number or --security-code")
	}
	_, item, err := findOpenItem(ctx, command, typed, false)
	if err != nil {
		return err
	}
	what, value, err := valueToCopy(command, item)
	if err != nil {
		return err
	}
	clearAfter := int(command.Int("clear-after"))
	// Whatever ends the wait, the secret is not left on the clipboard: the time
	// passing, Ctrl-C, the terminal closing (SIGHUP), or the process being asked
	// to end. The signals are caught
	// before the secret is copied, so there is no moment it is there and they
	// are not.
	signals := make(chan os.Signal, 1)
	if clearAfter > 0 {
		signal.Notify(signals, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
		defer signal.Stop(signals)
	}
	tool, err := copyToClipboard(ctx, value)
	if err != nil {
		return err
	}
	if tool == "" {
		// A terminal acts on control characters, and a value that has some (from
		// a shared item, an owner chose it) could rewrite the screen or load the
		// clipboard. Showing it with the characters escaped would show a value
		// that is not the one saved, so it is not printed.
		if strings.ContainsFunc(value, cmd.IsTerminalControl) {
			return fmt.Errorf("this computer has no clipboard program (wl-copy, xclip, xsel or pbcopy), and the %s of %s has control characters that a terminal would act on, so it is not printed; 'teanode passwords show --reveal --json' shows it with them escaped", what, item.Name())
		}
		fmt.Fprintln(os.Stderr, "warning: this computer has no clipboard program (wl-copy, xclip, xsel or pbcopy), so the value is printed instead")
		// The person asked for the value; it goes to the terminal, not a log.
		if _, err := os.Stdout.WriteString(value + "\n"); err != nil {
			return err
		}
		return nil
	}
	if clearAfter <= 0 {
		fmt.Printf("copied the %s of %s to the clipboard\n", what, cmd.ForTerminal(item.Name()))
		return nil
	}
	fmt.Printf("copied the %s of %s to the clipboard; clearing it in %d seconds (Ctrl-C clears it now)\n", what, cmd.ForTerminal(item.Name()), clearAfter)
	select {
	case <-time.After(time.Duration(clearAfter) * time.Second):
	case <-signals:
	case <-ctx.Done():
	}
	// A context that was cancelled cannot run the program that clears.
	if _, err := clearClipboardIfStillHolding(context.WithoutCancel(ctx), value); err != nil {
		return fmt.Errorf("cannot clear the clipboard: %w", err)
	}
	return nil
}

// valueToCopy is the secret a copy asks for, and what to call it.
func valueToCopy(command *cli.Command, item *passwordsItem) (what, value string, err error) {
	isMissing := func(name string) error {
		return fmt.Errorf("%s has no %s", item.Name(), name)
	}
	switch {
	case command.Bool("code"):
		if item.Login == nil || item.Login.OneTimeCodeURI == "" {
			return "", "", isMissing("one-time code")
		}
		setting, err := passwords.ParseOneTimeCodeURI(item.Login.OneTimeCodeURI)
		if err != nil {
			return "", "", fmt.Errorf("%s has a one-time code address that cannot be used: %w", item.Name(), err)
		}
		code, err := setting.CodeAt(time.Now())
		return "one-time code", code, err
	case command.Bool("user-name"):
		if item.Login == nil || item.Login.UserName == "" {
			return "", "", isMissing("user name")
		}
		return "user name", item.Login.UserName, nil
	case command.Bool("number"):
		if item.Card == nil || item.Card.Number == "" {
			return "", "", isMissing("card number")
		}
		return "card number", item.Card.Number, nil
	case command.Bool("security-code"):
		if item.Card == nil || item.Card.SecurityCode == "" {
			return "", "", isMissing("security code")
		}
		return "security code", item.Card.SecurityCode, nil
	}
	switch {
	case item.Login != nil:
		if item.Login.Password == "" {
			return "", "", isMissing("password")
		}
		return "password", item.Login.Password, nil
	case item.Card != nil:
		if item.Card.Number == "" {
			return "", "", isMissing("card number")
		}
		return "card number", item.Card.Number, nil
	}
	if item.Note.Text == "" {
		return "", "", isMissing("text")
	}
	return "text", item.Note.Text, nil
}

// oneTimeCodeAddress turns what a person typed for a one-time code into the
// address that is kept: an otpauth:// address as it is, or a base32 secret
// made into one named for the item.
func oneTimeCodeAddress(typed, name string) (string, error) {
	address, err := passwords.OneTimeCodeURIFromText(typed, name)
	if err != nil {
		return "", cmd.Usage("--one-time-code is not an otpauth:// address or a base32 secret: " + errorprefix.ForPerson(err))
	}
	return address, nil
}

// isTerminalInput is whether the person is typing at this command.
func isTerminalInput() bool {
	return term.IsTerminal(int(os.Stdin.Fd()))
}

// applyFieldFlags sets the fields the person gave a flag for on an item. A new
// item asks for the secrets it was not given when it can ask on a terminal.
func applyFieldFlags(command *cli.Command, item *passwordsItem, isNew bool) error {
	if err := checkFlagsForKind(command, item.Kind); err != nil {
		return err
	}
	if command.IsSet("name") {
		name := strings.TrimSpace(command.String("name"))
		if name == "" {
			return cmd.Usage("--name is empty")
		}
		setItemName(item, name)
	}
	if command.IsSet("folder") {
		setItemFolder(item, strings.TrimSpace(command.String("folder")))
	}
	switch {
	case item.Login != nil:
		return applyLoginFlags(command, item, isNew)
	case item.Card != nil:
		return applyCardFlags(command, item.Card, isNew)
	}
	return applyNoteFlags(command, item.Note)
}

func setItemName(item *passwordsItem, name string) {
	switch {
	case item.Login != nil:
		item.Login.Name = name
	case item.Card != nil:
		item.Card.Name = name
	case item.Note != nil:
		item.Note.Name = name
	}
}

func setItemFolder(item *passwordsItem, folder string) {
	switch {
	case item.Login != nil:
		item.Login.Folder = folder
	case item.Card != nil:
		item.Card.Folder = folder
	case item.Note != nil:
		item.Note.Folder = folder
	}
}

func applyLoginFlags(command *cli.Command, item *passwordsItem, isNew bool) error {
	login := item.Login
	if command.IsSet("user-name") {
		login.UserName = command.String("user-name")
	}
	if command.IsSet("site") {
		login.Sites = nil
		for _, site := range command.StringSlice("site") {
			login.Sites = append(login.Sites, strings.TrimSpace(site))
		}
	}
	for _, site := range command.StringSlice("add-site") {
		login.Sites = append(login.Sites, strings.TrimSpace(site))
	}
	if command.IsSet("notes") {
		login.Notes = command.String("notes")
	}
	if command.IsSet("one-time-code") && command.Bool("one-time-code-stdin") {
		return cmd.Usage("give the one-time code one way: --one-time-code or --one-time-code-stdin")
	}
	isPasswordGiven := 0
	for _, flag := range []string{"password", "password-stdin", "generate"} {
		if command.IsSet(flag) {
			isPasswordGiven++
		}
	}
	if isPasswordGiven > 1 {
		return cmd.Usage("give the password one way: --password, --password-stdin or --generate")
	}
	switch {
	case command.IsSet("password"):
		login.Password = command.String("password")
	case command.Bool("password-stdin"):
		password, err := readHiddenLine(command, "", true, "password-stdin")
		if err != nil {
			return err
		}
		login.Password = password
	case command.Bool("generate"):
		password, err := generatePassword(int(command.Int("length")), !command.Bool("no-symbols"))
		if err != nil {
			return err
		}
		login.Password = password
	case isNew && isTerminalInput():
		password, err := readHiddenLine(command, "Password (empty for none): ", false, "password-stdin")
		if err != nil {
			return err
		}
		login.Password = password
	}
	// Standard input is read in the order the flags are described: the
	// passphrase, then the password, then the one-time code.
	var typedOneTimeCode string
	switch {
	case command.IsSet("one-time-code"):
		typedOneTimeCode = command.String("one-time-code")
	case command.Bool("one-time-code-stdin"):
		line, err := readHiddenLine(command, "", true, "one-time-code-stdin")
		if err != nil {
			return err
		}
		typedOneTimeCode = line
	default:
		return nil
	}
	address, err := oneTimeCodeAddress(typedOneTimeCode, login.Name)
	if err != nil {
		return err
	}
	login.OneTimeCodeURI = address
	return nil
}

func applyCardFlags(command *cli.Command, card *passwords.CardFields, isNew bool) error {
	for _, field := range []struct {
		flag   string
		target *string
	}{
		{"cardholder-name", &card.CardholderName}, {"expiry-month", &card.ExpiryMonth}, {"expiry-year", &card.ExpiryYear}, {"brand", &card.Brand}, {"notes", &card.Notes},
	} {
		if command.IsSet(field.flag) {
			*field.target = command.String(field.flag)
		}
	}
	// Standard input is read in the order the flags are described: the
	// passphrase, then the number, then the security code.
	for _, field := range []struct {
		flag   string
		prompt string
		target *string
	}{
		{"number", "Card number: ", &card.Number}, {"security-code", "Security code (empty for none): ", &card.SecurityCode},
	} {
		standardInputFlag := field.flag + "-stdin"
		switch {
		case command.IsSet(field.flag) && command.Bool(standardInputFlag):
			return cmd.Usage(fmt.Sprintf("give the card's %s one way: --%s or --%s", strings.ReplaceAll(field.flag, "-", " "), field.flag, standardInputFlag))
		case command.IsSet(field.flag):
			*field.target = command.String(field.flag)
		case command.Bool(standardInputFlag):
			typed, err := readHiddenLine(command, "", true, standardInputFlag)
			if err != nil {
				return err
			}
			*field.target = typed
		case isNew && isTerminalInput():
			typed, err := readHiddenLine(command, field.prompt, false, standardInputFlag)
			if err != nil {
				return err
			}
			*field.target = typed
		}
	}
	return nil
}

func applyNoteFlags(command *cli.Command, note *passwords.NoteFields) error {
	switch {
	case command.IsSet("text") && command.Bool("text-stdin"):
		return cmd.Usage("give the text one way: --text or --text-stdin")
	case command.IsSet("text"):
		note.Text = command.String("text")
	case command.Bool("text-stdin"):
		text, err := readStandardInputToEnd(command)
		if err != nil {
			return err
		}
		note.Text = text
	}
	return nil
}

func runPasswordsAdd(ctx context.Context, command *cli.Command) error {
	if command.Args().Len() > 1 {
		return cmd.Usage("usage: teanode passwords add [name] [flags]")
	}
	kind := passwords.ItemKind(command.String("kind"))
	if !kind.IsValid() {
		return cmd.Usage("--kind is login, card or note")
	}
	if command.IsSet("name") && command.Args().Len() == 1 {
		return cmd.Usage("give the name as an argument or with --name, not both")
	}
	item := &passwordsItem{Kind: kind}
	switch kind {
	case passwords.ItemKindLogin:
		item.Login = &passwords.LoginFields{}
	case passwords.ItemKindCard:
		item.Card = &passwords.CardFields{}
	case passwords.ItemKindNote:
		item.Note = &passwords.NoteFields{}
	}
	if name := strings.TrimSpace(command.Args().First()); name != "" {
		setItemName(item, name)
	}
	// Unlock first: the passphrase is the first line of standard input, and a
	// password or a note's text comes after it.
	session, err := openPasswordsForCommand(ctx, command)
	if err != nil {
		return err
	}
	if err := applyFieldFlags(command, item, true); err != nil {
		return err
	}
	if item.Name() == "" {
		return cmd.Usage("give the item a name: teanode passwords add <name>")
	}
	view, err := session.saveNewItem(kind, item.Fields())
	if err != nil {
		return cmd.Describe(command, err)
	}
	item.View = view
	if command.Bool("json") {
		return cmd.PrintJSON(summarizeItem(item))
	}
	fmt.Printf("added %s (%s)\n", cmd.ForTerminal(item.Name()), cmd.ForTerminal(view.ID))
	if command.Bool("generate") {
		fmt.Printf("it has a generated password; 'teanode passwords copy %s' copies it\n", cmd.ForTerminal(view.ID))
	}
	return nil
}

func runPasswordsEdit(ctx context.Context, command *cli.Command) error {
	typed, err := itemFindingArgument(command, "usage: teanode passwords edit <item> [flags]")
	if err != nil {
		return err
	}
	session, item, err := findOpenItem(ctx, command, typed, false)
	if err != nil {
		return err
	}
	if !item.IsOwner() {
		return fmt.Errorf("%s is shared with you by %s, and only its owner changes it", cmd.ForTableCell(item.Name()), cmd.ForTableCell(item.View.OwnerName))
	}
	// An item whose access narrowed gets its new key before it is changed.
	if item.View.NeedsNewKey {
		waiting, err := session.rekeyItem(item, nil, rekeyAutomatic)
		if err != nil {
			return fmt.Errorf("the item needed a new key first: %w", cmd.Describe(command, err))
		}
		printWaitingRecipients(waiting)
	}
	if err := applyFieldFlags(command, item, false); err != nil {
		return err
	}
	view, err := session.saveChangedItem(item)
	if err != nil {
		return cmd.Describe(command, err)
	}
	item.View = view
	if command.Bool("json") {
		return cmd.PrintJSON(summarizeItem(item))
	}
	fmt.Printf("changed %s\n", cmd.ForTerminal(item.Name()))
	return nil
}

func runPasswordsDelete(ctx context.Context, command *cli.Command) error {
	typed, err := itemFindingArgument(command, "usage: teanode passwords delete <item> [--forever]")
	if err != nil {
		return err
	}
	if command.Bool("forever") {
		return runPasswordsPurge(ctx, command, typed)
	}
	session, item, err := findOpenItem(ctx, command, typed, false)
	if err != nil {
		return err
	}
	if !item.IsOwner() {
		return fmt.Errorf("%s is shared with you by %s, and only its owner deletes it", cmd.ForTableCell(item.Name()), cmd.ForTableCell(item.View.OwnerName))
	}
	view, err := client.DeletePasswordItem(ctx, session.connection, item.View.ID)
	if err != nil {
		return cmd.Describe(command, err)
	}
	if err := refuseAnswerAboutAnotherItem(item.View.ID, view); err != nil {
		return err
	}
	item.View = view
	if command.Bool("json") {
		return cmd.PrintJSON(summarizeItem(item))
	}
	fmt.Printf("deleted %s; %s\n", cmd.ForTerminal(item.Name()), passwordsRestoreWords)
	return nil
}

// runPasswordsVersions would list the earlier versions of an item. The server
// lists them only to the person's own tap, which a command line never has, so
// it is refused at once, before the passphrase is asked for, and says where it
// is done.
func runPasswordsVersions(ctx context.Context, command *cli.Command) error {
	if _, err := itemFindingArgument(command, "usage: teanode passwords versions <item>"); err != nil {
		return err
	}
	return cmd.NewDescribedError(passwordsSentenceError(passwordsVersionsTapSentence))
}

// runPasswordsPurge removes an item that is already deleted for good. It needs
// the person's tap, which a command line never has, so it is refused at once,
// before the passphrase is asked for, and says where it is done.
func runPasswordsPurge(ctx context.Context, command *cli.Command, typed string) error {
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	if err := refuseWithoutPasswordsTap(ctx, command, connection, passwordsPurgeTapSentence); err != nil {
		return err
	}
	session, err := openPasswordsForCommand(ctx, command)
	if err != nil {
		return err
	}
	items, err := session.loadItems(true)
	if err != nil {
		return cmd.Describe(command, err)
	}
	item, err := findItem(items, typed)
	if err != nil {
		return err
	}
	if !item.IsOwner() {
		return fmt.Errorf("%s is shared with you by %s, and only its owner removes it", cmd.ForTableCell(item.Name()), cmd.ForTableCell(item.View.OwnerName))
	}
	if item.View.DeletedAt == nil {
		return fmt.Errorf("%s is not deleted; 'teanode passwords delete %s' moves it to recently deleted first", cmd.ForTerminal(item.Name()), cmd.ForTerminal(item.View.ID))
	}
	if err := cmd.Confirm(command, "This removes "+cmd.ForTerminal(item.Name())+" and its old versions for good. Nobody can get them back, not even whoever runs this server."); err != nil {
		return err
	}
	if err := client.PurgePasswordItem(ctx, session.connection, item.View.ID); err != nil {
		return describeTapRequired(cmd.Describe(command, err), passwordsPurgeTapSentence)
	}
	if command.Bool("json") {
		return cmd.PrintJSON(map[string]any{"id": item.View.ID, "isPurged": true})
	}
	fmt.Printf("removed %s for good\n", cmd.ForTerminal(item.Name()))
	return nil
}

func runPasswordsRestore(ctx context.Context, command *cli.Command) error {
	typed, err := itemFindingArgument(command, "usage: teanode passwords restore <item>; 'teanode passwords list --deleted' lists them")
	if err != nil {
		return err
	}
	// Bringing an item back lets the people it was shared with wait for keys
	// again, so the server wants the person's tap. Find that out before the
	// passphrase is asked for.
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	if err := refuseWithoutPasswordsTap(ctx, command, connection, passwordsRestoreTapSentence); err != nil {
		return err
	}
	session, item, err := findOpenItem(ctx, command, typed, true)
	if err != nil {
		return err
	}
	view, err := client.RestorePasswordItem(ctx, session.connection, item.View.ID)
	if err != nil {
		return describeTapRequired(cmd.Describe(command, err), passwordsRestoreTapSentence)
	}
	if err := refuseAnswerAboutAnotherItem(item.View.ID, view); err != nil {
		return err
	}
	item.View = view
	if command.Bool("json") {
		return cmd.PrintJSON(summarizeItem(item))
	}
	fmt.Printf("restored %s\n", cmd.ForTerminal(item.Name()))
	return nil
}

func runPasswordsShare(ctx context.Context, command *cli.Command) error {
	if command.Bool("waiting") {
		if command.Args().Len() != 0 {
			return cmd.Usage("usage: teanode passwords share --waiting")
		}
		return runPasswordsShareWaiting(ctx, command)
	}
	if command.Args().Len() != 2 {
		return cmd.Usage("usage: teanode passwords share <item> <username|circle>; --waiting seals for people who have set Passwords up since")
	}
	// Sharing with somebody new needs the person's tap. Find that out before
	// the passphrase is asked for and before the person has compared a safety
	// code, so that none of it is done for nothing.
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	if err := refuseWithoutPasswordsTap(ctx, command, connection, passwordsShareTapSentence); err != nil {
		return err
	}
	session, item, err := findOpenItem(ctx, command, command.Args().Get(0), false)
	if err != nil {
		return err
	}
	if !item.IsOwner() {
		return fmt.Errorf("%s is shared with you by %s, and only its owner shares it", cmd.ForTableCell(item.Name()), cmd.ForTableCell(item.View.OwnerName))
	}
	typed := strings.TrimSpace(command.Args().Get(1))
	granteeUserId, granteeCircleId, described, err := cmd.ShareTarget(ctx, session.connection, typed)
	if err != nil {
		return cmd.Describe(command, err)
	}
	newRecipients, err := client.ListPasswordRecipients(ctx, session.connection, granteeUserId, granteeCircleId)
	if err != nil {
		return cmd.DescribeNotFound(command, err, typed)
	}
	typedUserNames := map[string]string{}
	if granteeUserId != "" {
		// A person asked for must be the person answered with.
		if len(newRecipients) != 1 || newRecipients[0].UserID != granteeUserId || !strings.EqualFold(newRecipients[0].Username, typed) {
			return fmt.Errorf("the server answered with a different person than %q, whom you asked to share with; nothing was shared", typed)
		}
		typedUserNames[granteeUserId] = typed
	}
	// An item whose sharing cannot be believed is set again from nothing, so
	// the server must not list anybody on it. One whose access narrowed gets
	// its new key before anything is added.
	if err := item.refuseWhileServerListsPeople(); err != nil {
		return err
	}
	if item.View.NeedsNewKey {
		waiting, err := session.rekeyItem(item, nil, rekeyAutomatic)
		if err != nil {
			return fmt.Errorf("the item needed a new key first: %w", cmd.Describe(command, err))
		}
		printWaitingRecipients(waiting)
	}
	grantees := existingGrantees(item.View)
	isAlreadyShared := false
	for _, grantee := range grantees {
		isAlreadyShared = isAlreadyShared || sameGrantee(grantee, granteeUserId, granteeCircleId)
	}
	if !isAlreadyShared {
		grantees = append(grantees, newGrantee(granteeUserId, granteeCircleId))
	}
	// Who is a member of which circle is the server's word, here for the
	// circle being shared with too.
	circleIds := circleIdsOfRecipients(item.View.Shares)
	circleNames := circleNamesOfShares(item.View.Shares)
	targetUserIds := map[string]bool{}
	for _, recipient := range newRecipients {
		targetUserIds[recipient.UserID] = true
	}
	if granteeCircleId != "" {
		circleNames[granteeCircleId] = described
		for _, recipient := range newRecipients {
			circleIds[recipient.UserID] = append(circleIds[recipient.UserID], granteeCircleId)
		}
	}
	newAccess := withGrantee(item.VerifiedAccess, granteeUserId, granteeCircleId)
	return setItemShares(ctx, command, session, item, newAccess, grantees, append(existingRecipients(item.View), newRecipients...), circleIds, circleNames, targetUserIds, typedUserNames,
		"sharing "+cmd.ForTerminal(item.Name())+" with "+cmd.ForTerminal(described))
}

func newGrantee(granteeUserId, granteeCircleId string) *client.PasswordShareGranteeInput {
	grantee := &client.PasswordShareGranteeInput{}
	if granteeUserId != "" {
		grantee.GranteeUserID = &granteeUserId
	}
	if granteeCircleId != "" {
		grantee.GranteeCircleID = &granteeCircleId
	}
	return grantee
}

func sameGrantee(grantee *client.PasswordShareGranteeInput, granteeUserId, granteeCircleId string) bool {
	return (grantee.GranteeUserID != nil && *grantee.GranteeUserID == granteeUserId) ||
		(grantee.GranteeCircleID != nil && *grantee.GranteeCircleID == granteeCircleId)
}

// existingGrantees are who the item is shared with now.
func existingGrantees(view *client.PasswordItemView) []*client.PasswordShareGranteeInput {
	grantees := []*client.PasswordShareGranteeInput{}
	for _, share := range view.Shares {
		grantee := &client.PasswordShareGranteeInput{GranteeUserID: share.GranteeUserID, GranteeCircleID: share.GranteeCircleID}
		grantees = append(grantees, grantee)
	}
	return grantees
}

// existingRecipients are everyone the item's shares reach now.
func existingRecipients(view *client.PasswordItemView) []*client.PasswordRecipientView {
	var recipients []*client.PasswordRecipientView
	for _, share := range view.Shares {
		recipients = append(recipients, share.Recipients...)
	}
	return recipients
}

// setItemShares widens who the item is shared with, in the order that keeps the
// sealed record from ever being wider than what the person chose: the keys are
// recorded, the item's fields are saved with the new access record, and only
// then does the server learn of the new share. A key is sealed only for a
// recipient who has Passwords set up and has no key for the item yet, and who
// the new record reaches, for the public key this computer records for them
// (nobody is asked about it). People who already have a key keep it: nothing is
// sealed again for them. targetUserIDs are the people the person named, or the
// members of the circle they named: a key is sealed for them, and for nobody
// else this computer did not seal the item for before; the others are left to
// rekey. The people sealed for, and the person named when they have no key
// yet, are written down as the ones this computer acted for, and a circle
// member who got the item for the first time is told in one line.
func setItemShares(ctx context.Context, command *cli.Command, session *passwordsSession, item *passwordsItem, newAccess *passwords.PasswordAccess,
	grantees []*client.PasswordShareGranteeInput, recipients []*client.PasswordRecipientView, circleIds map[string][]string, circleNames map[string]string,
	targetUserIds map[string]bool, typedUserNames map[string]string, doing string) error {
	var newlyReached, waiting, notSealedFor, tooMuchShared []*client.PasswordRecipientView
	reachedCount := 0
	seen := map[string]bool{}
	for _, recipient := range recipients {
		if seen[recipient.UserID] {
			continue
		}
		seen[recipient.UserID] = true
		switch {
		case !passwords.IsReachedByAccess(newAccess, recipient.UserID, circleIds[recipient.UserID]):
			fmt.Fprintf(os.Stderr, "note: the server lists %s as having this item, but you did not share it with them, so no key is sealed for them\n",
				cmd.ForTerminal(textFromServer(recipient.Username)))
		case recipient.PublicKey == "":
			waiting = append(waiting, recipient)
		case recipient.HasKey:
			// Already holds the item key; nothing is sealed for them again.
			reachedCount++
		case recipient.HasTooMuchShared:
			// The server would refuse a key for them; they keep waiting.
			tooMuchShared = append(tooMuchShared, recipient)
		case !targetUserIds[recipient.UserID] && !slices.Contains(item.SealedForUserIDs, recipient.UserID):
			notSealedFor = append(notSealedFor, recipient)
		default:
			newlyReached = append(newlyReached, recipient)
		}
	}
	if err := session.recordRecipientKeys(newlyReached, typedUserNames); err != nil {
		return err
	}
	keys := []*client.PasswordShareKeyInput{}
	for _, recipient := range newlyReached {
		key, err := session.sealItemKeyFor(item.View.ID, item.ItemKey, item.View.ItemKey, recipient)
		if err != nil {
			return err
		}
		keys = append(keys, key.ForShare())
	}
	// The record first: if the server call fails the record is wider than the
	// shares, which lets nobody in, and the same command again finishes it.
	if err := session.saveItemWithAccess(item, newAccess); err != nil {
		return cmd.Describe(command, err)
	}
	view, err := client.SetPasswordItemShares(ctx, session.connection, &client.SetPasswordItemSharesInput{ItemID: item.View.ID, Grantees: grantees, Keys: keys})
	if err != nil {
		return describeTapRequired(cmd.Describe(command, err), passwordsShareTapSentence)
	}
	if err := refuseAnswerAboutAnotherItem(item.View.ID, view); err != nil {
		return err
	}
	item.View = view
	circleNotices := item.circleMemberLines(newAccess, newlyReached, circleIds, circleNames)
	var actedForUserIds []string
	for _, recipient := range newlyReached {
		actedForUserIds = append(actedForUserIds, recipient.UserID)
	}
	for _, recipient := range waiting {
		// The person this command named, who has no key yet: the command is the
		// person's own word that the item is for them, so share --waiting may
		// give them the key later.
		if _, isTyped := typedUserNames[recipient.UserID]; isTyped {
			actedForUserIds = append(actedForUserIds, recipient.UserID)
		}
	}
	session.rememberSealedFor(item, actedForUserIds)
	for _, line := range circleNotices {
		keyNoticeLine(line)
	}
	if len(notSealedFor) > 0 {
		keyNoticeLine(needsYouWords(item.View.ID, namesOf(notSealedFor)+" cannot open it yet, because this computer never gave them this item's key"))
	}
	if command.Bool("json") {
		return cmd.PrintJSON(summarizeItem(item))
	}
	fmt.Printf("%s: %s can open it\n", doing, peopleWords(reachedCount+len(keys)))
	for _, recipient := range waiting {
		fmt.Printf("%s (%s) has not set up Passwords yet; run 'teanode passwords share --waiting' once they have\n", cmd.ForTerminal(recipient.Name), cmd.ForTerminal(recipient.Username))
	}
	for _, recipient := range tooMuchShared {
		fmt.Printf("%s has too much shared with them\n", namesOf([]*client.PasswordRecipientView{recipient}))
	}
	return nil
}

func runPasswordsUnshare(ctx context.Context, command *cli.Command) error {
	if command.Args().Len() < 1 || command.Args().Len() > 2 {
		return cmd.Usage("usage: teanode passwords unshare <item> [username|circle]")
	}
	session, item, err := findOpenItem(ctx, command, command.Args().Get(0), false)
	if err != nil {
		return err
	}
	if !item.IsOwner() {
		return fmt.Errorf("%s is shared with you by %s, and only its owner changes who it is shared with", cmd.ForTableCell(item.Name()), cmd.ForTableCell(item.View.OwnerName))
	}
	remaining := []*client.PasswordShareView{}
	doing := "stopped sharing " + cmd.ForTerminal(item.Name())
	// With no person or circle named, everyone is taken off.
	changeAccess := func(access *passwords.PasswordAccess) *passwords.PasswordAccess {
		return passwords.AccessWithGrantees(access, []passwords.PasswordGrantee{})
	}
	if command.Args().Len() == 2 {
		typed := command.Args().Get(1)
		granteeUserId, granteeCircleId, described, err := cmd.ShareTarget(ctx, session.connection, typed)
		if err != nil {
			return cmd.Describe(command, err)
		}
		isShared := false
		for _, share := range item.View.Shares {
			if (share.GranteeUserID != nil && *share.GranteeUserID == granteeUserId) || (share.GranteeCircleID != nil && *share.GranteeCircleID == granteeCircleId) {
				isShared = true
				continue
			}
			remaining = append(remaining, share)
		}
		for _, grantee := range item.sealedGrantees() {
			isShared = isShared || isSameGrantee(grantee, granteeUserId, granteeCircleId)
		}
		changeAccess = func(access *passwords.PasswordAccess) *passwords.PasswordAccess {
			return withoutGrantee(access, granteeUserId, granteeCircleId)
		}
		if !isShared {
			// The item may be shared with nobody new here because an earlier
			// run took them off but could not give the item a new key. Running
			// the command again must finish that, so it goes on to the new key.
			doing = cmd.ForTerminal(item.Name()) + " was not shared with " + cmd.ForTerminal(described) + ", and now has a new key anyway"
		} else {
			doing = "stopped sharing " + cmd.ForTerminal(item.Name()) + " with " + cmd.ForTerminal(described)
		}
	}
	// Sharing that cannot be believed cannot be narrowed to one person: the
	// signed record starts again from nobody, so everyone is taken off.
	if item.AccessCheck == accessCheckNotVerified || item.AccessCheck == accessCheckReplayed {
		remaining = []*client.PasswordShareView{}
		fmt.Fprintln(os.Stderr, "note: this item's sharing could not be believed, so everyone is taken off it; share it again with the people who should have it")
	}
	// Narrowing, in this order: the server stops sharing, then the item is
	// re-keyed with the narrower record sealed in its fields. Nobody new is
	// reached, so no key is sealed here. The server forgets the keys of the
	// people no longer reached; the people who are still reached get a key for
	// the new item key below.
	remainingView := &client.PasswordItemView{Shares: remaining}
	view, err := client.SetPasswordItemShares(ctx, session.connection, &client.SetPasswordItemSharesInput{
		ItemID: item.View.ID, Grantees: existingGrantees(remainingView), Keys: []*client.PasswordShareKeyInput{},
	})
	if err != nil {
		return cmd.Describe(command, err)
	}
	if err := refuseAnswerAboutAnotherItem(item.View.ID, view); err != nil {
		return err
	}
	item.View = view
	// The people taken off may hold a sealed copy of the item key. A new key
	// means the copy opens nothing saved from now on.
	waiting, err := session.rekeyItem(item, changeAccess, rekeyNarrowing)
	if err != nil {
		return fmt.Errorf("%s: %w", passwordsRekeyFailedWords, cmd.Describe(command, err))
	}
	if command.Bool("json") {
		return cmd.PrintJSON(summarizeItem(item))
	}
	fmt.Println(doing)
	printWaitingRecipients(waiting)
	return nil
}

func runPasswordsShareWaiting(ctx context.Context, command *cli.Command) error {
	session, err := openPasswordsForCommand(ctx, command)
	if err != nil {
		return err
	}
	waiting, err := client.ListWaitingPasswordShares(ctx, session.connection)
	if err != nil {
		return cmd.Describe(command, err)
	}
	if len(waiting) == 0 {
		if command.Bool("json") {
			return cmd.PrintJSON(map[string]any{"sealedCount": 0})
		}
		fmt.Println("nobody is waiting")
		return nil
	}
	items, err := session.loadItems(false)
	if err != nil {
		return cmd.Describe(command, err)
	}
	owned := map[string]*passwordsItem{}
	for _, item := range items {
		if item.IsOwner() {
			owned[item.View.ID] = item
		}
	}
	// An item whose access narrowed is given its new key before anybody is
	// sealed a key for it, so nobody new is given the old one. The people it
	// reaches who can be are sealed the new key by the re-key, so the list of
	// who is waiting is read again.
	isRekeyed := false
	leftForPerson := map[string]bool{}
	for _, each := range waiting {
		item := owned[each.ItemID]
		if item == nil || !item.View.NeedsNewKey || leftForPerson[item.View.ID] {
			continue
		}
		if err := item.refuseWithoutVerifiedAccess("left alone"); err != nil {
			fmt.Fprintf(os.Stderr, "note: %s: %s\n", cmd.ForTerminal(item.Name()), cmd.ForTerminal(errorprefix.ForPerson(err)))
			continue
		}
		if _, err := session.rekeyItem(item, nil, rekeyAutomatic); err != nil {
			if errors.Is(err, errPasswordsNeedsYou) {
				// Left for the person: nobody is given a key for this item here.
				keyNoticeLine(cmd.ForTerminal(errorprefix.ForPerson(err)))
				leftForPerson[item.View.ID] = true
				continue
			}
			return fmt.Errorf("%s needed a new key first: %w", cmd.ForTerminal(item.Name()), cmd.Describe(command, err))
		}
		isRekeyed = true
	}
	if isRekeyed {
		waiting, err = client.ListWaitingPasswordShares(ctx, session.connection)
		if err != nil {
			return cmd.Describe(command, err)
		}
	}
	// The server's list says who is waiting; it does not say who may have the
	// item. A key is sealed only for somebody the item's own sealed record
	// reaches, so an item the server lists for a person it is not shared with
	// gets no key, and no question about it.
	var reachedWaiting []*client.PasswordWaitingShareView
	var recipients []*client.PasswordRecipientView
	seen := map[string]bool{}
	isTold := map[string]bool{}
	isTooMuchTold := map[string]bool{}
	hasMoreWaiting := false
	for _, each := range waiting {
		if each.HasMoreWaiting {
			hasMoreWaiting = true
		}
		item := owned[each.ItemID]
		if item == nil || each.Recipient == nil || each.Recipient.PublicKey == "" || leftForPerson[item.View.ID] {
			continue
		}
		if each.Recipient.HasTooMuchShared {
			// The server would refuse a key for them, so none is tried; said once.
			if !isTooMuchTold[each.Recipient.UserID] {
				isTooMuchTold[each.Recipient.UserID] = true
				keyNoticeLine(namesOf([]*client.PasswordRecipientView{each.Recipient}) + " has too much shared with them")
			}
			continue
		}
		if !item.isReachedBySealedAccess(each.Recipient, circleIdsOfRecipients(item.View.Shares)) {
			fmt.Fprintf(os.Stderr, "note: the server lists %s as waiting for %s, but you did not share it with them, so no key is sealed for them\n",
				cmd.ForTerminal(textFromServer(each.Recipient.Username)), cmd.ForTerminal(item.Name()))
			continue
		}
		// Only somebody this computer itself gave the item key to, or shared the
		// item with at the person's command, is given a key here. Anyone else is
		// left to rekey: the server's list of who waits is not enough.
		if !slices.Contains(item.SealedForUserIDs, each.Recipient.UserID) {
			if !isTold[item.View.ID+"\x00"+each.Recipient.UserID] {
				isTold[item.View.ID+"\x00"+each.Recipient.UserID] = true
				keyNoticeLine(needsYouWords(item.View.ID, namesOf([]*client.PasswordRecipientView{each.Recipient})+" is waiting for "+cmd.ForTerminal(item.Name())+", but this computer never gave them this item's key"))
			}
			continue
		}
		reachedWaiting = append(reachedWaiting, each)
		if !seen[each.Recipient.UserID] {
			seen[each.Recipient.UserID] = true
			recipients = append(recipients, each.Recipient)
		}
	}
	if err := session.recordRecipientKeys(recipients, nil); err != nil {
		return err
	}
	keys := []*client.PasswordItemShareKeyInput{}
	for _, each := range reachedWaiting {
		item := owned[each.ItemID]
		key, err := session.sealItemKeyFor(item.View.ID, item.ItemKey, item.View.ItemKey, each.Recipient)
		if err != nil {
			return err
		}
		keys = append(keys, key)
	}
	sealedCount, err := client.AddPasswordShareKeys(ctx, session.connection, keys)
	if err != nil {
		return cmd.Describe(command, err)
	}
	if command.Bool("json") {
		return cmd.PrintJSON(map[string]any{"sealedCount": sealedCount, "hasMoreWaiting": hasMoreWaiting})
	}
	fmt.Printf("sealed %s for the people who were waiting\n", cmd.CountWords(sealedCount, "item"))
	if hasMoreWaiting {
		fmt.Println("more are waiting: run this again")
	}
	return nil
}

func runPasswordsAgent(ctx context.Context, command *cli.Command) error {
	if command.Args().Len() != 2 {
		return cmd.Usage("usage: teanode passwords agent on|off <item>")
	}
	isOn := false
	switch strings.ToLower(command.Args().Get(0)) {
	case "on":
		isOn = true
	case "off":
	default:
		return cmd.Usage("usage: teanode passwords agent on|off <item>")
	}
	if isOn {
		connection, err := cmd.OpenClient(command)
		if err != nil {
			return err
		}
		if err := refuseWithoutPasswordsTap(ctx, command, connection, passwordsAgentTapSentence); err != nil {
			return err
		}
	}
	session, item, err := findOpenItem(ctx, command, command.Args().Get(1), false)
	if err != nil {
		return err
	}
	if !item.IsOwner() {
		return fmt.Errorf("%s is shared with you by %s, and only its owner can let the agent use it", cmd.ForTableCell(item.Name()), cmd.ForTableCell(item.View.OwnerName))
	}
	if item.Card != nil {
		return errors.New("a card cannot be used by the agent")
	}
	if !isOn {
		return turnOffAgentUse(command, session, item)
	}
	// An item whose sharing cannot be believed is set again from nothing, so
	// the server must not list anybody on it. One whose access narrowed gets
	// its new key before anything is added.
	if err := item.refuseWhileServerListsPeople(); err != nil {
		return err
	}
	if item.View.NeedsNewKey {
		waiting, err := session.rekeyItem(item, nil, rekeyAutomatic)
		if err != nil {
			return fmt.Errorf("the item needed a new key first: %w", cmd.Describe(command, err))
		}
		printWaitingRecipients(waiting)
	}
	warning := "This lets TeaNode's agent sign in with " + cmd.ForTerminal(item.Name()) + " in its browser, on the item's own sites, in any run of your agent, scheduled ones included. It never shows the password to the model."
	if item.Note != nil {
		warning = "This lets TeaNode's agent read the note " + cmd.ForTerminal(item.Name()) + ", which goes to your agent's model provider."
	}
	if err := cmd.Confirm(command, warning); err != nil {
		return err
	}
	itemKeyByAgentKey, err := session.sealItemKeyForAgent(item.View.ID, item.ItemKey)
	if err != nil {
		return cmd.Describe(command, err)
	}
	// Widening, in this order: the fields are saved with the record that lets
	// the agent use the item, then the server is asked to let it.
	if err := session.saveItemWithAccess(item, passwords.AccessWithAgentUse(item.VerifiedAccess, true)); err != nil {
		return cmd.Describe(command, err)
	}
	view, err := client.SetPasswordItemUsableByAgent(ctx, session.connection, &client.SetPasswordItemUsableByAgentInput{
		ItemID: item.View.ID, IsUsableByAgent: true, ItemKeyByAgentKey: itemKeyByAgentKey,
	})
	if err != nil {
		return describeTapRequired(cmd.Describe(command, err), passwordsAgentTapSentence)
	}
	if err := refuseAnswerAboutAnotherItem(item.View.ID, view); err != nil {
		return err
	}
	item.View = view
	session.rememberAgentCopy(item, true)
	if command.Bool("json") {
		return cmd.PrintJSON(summarizeItem(item))
	}
	fmt.Printf("the agent may use %s\n", cmd.ForTerminal(item.Name()))
	return nil
}

// turnOffAgentUse stops the agent using an item and gives the item a new item
// key in the same call, whose fields carry a record that no longer lets the
// agent use it, so that a copy of the old key the agent could open (from a copy
// of the database taken while it could) opens nothing saved later. People the
// item is shared with keep access. An item that
// neither the server nor the owner's own record let the agent use already has
// nothing to turn off.
func turnOffAgentUse(command *cli.Command, session *passwordsSession, item *passwordsItem) error {
	if !item.View.IsUsableByAgent && !item.isUsableByAgentBySealedAccess() && !item.View.NeedsNewKey {
		if command.Bool("json") {
			return cmd.PrintJSON(summarizeItem(item))
		}
		fmt.Printf("the agent could not use %s\n", cmd.ForTerminal(item.Name()))
		return nil
	}
	waiting, err := session.rekeyItem(item, func(access *passwords.PasswordAccess) *passwords.PasswordAccess {
		return passwords.AccessWithAgentUse(access, false)
	}, rekeyNarrowing)
	if err != nil {
		return cmd.Describe(command, err)
	}
	if command.Bool("json") {
		return cmd.PrintJSON(summarizeItem(item))
	}
	fmt.Printf("the agent may no longer use %s, and it has a new key\n", cmd.ForTerminal(item.Name()))
	printWaitingRecipients(waiting)
	return nil
}

// runPasswordsRekey gives an item the person owns a new item key, with the
// same record of who may have it. It is what an item the server marks as needing
// a new key waits for.
func runPasswordsRekey(ctx context.Context, command *cli.Command) error {
	typed, err := itemFindingArgument(command, "usage: teanode passwords rekey <item>")
	if err != nil {
		return err
	}
	session, item, err := findOpenItem(ctx, command, typed, false)
	if err != nil {
		return err
	}
	if !item.IsOwner() {
		return fmt.Errorf("%s is shared with you by %s, and only its owner gives it a new key", cmd.ForTableCell(item.Name()), cmd.ForTableCell(item.View.OwnerName))
	}
	// An item whose record lets the agent use it while the server has no copy
	// for the agent is given a record that says what the server has: the agent
	// cannot use the item, and rekey never widens access.
	changeAccess := item.rekeyAccessChange()
	hasLostAgentCopy := item.hasLostAgentCopy()
	// Who gets the key is said, and agreed to, before anything is sealed. An
	// item whose record cannot be believed is refused first, as rekeyItem
	// does, so nobody is asked about a re-key that cannot happen.
	if changeAccess == nil {
		if err := item.refuseWithoutVerifiedAccess("cannot give the item a new key"); err != nil {
			return err
		}
	}
	if err := confirmRekey(command, item.Name(), item.rekeyPlan(changeAccess)); err != nil {
		return err
	}
	waiting, err := session.rekeyItem(item, changeAccess, rekeyByPerson)
	if err != nil {
		return cmd.Describe(command, err)
	}
	if command.Bool("json") {
		return cmd.PrintJSON(summarizeItem(item))
	}
	fmt.Printf("%s has a new key\n", cmd.ForTerminal(item.Name()))
	if hasLostAgentCopy {
		fmt.Println("the agent could not use it and still cannot; letting it use the item again" + passwordsTapPlace)
	}
	printWaitingRecipients(waiting)
	return nil
}

func runPasswordsGenerate(ctx context.Context, command *cli.Command) error {
	password, err := generatePassword(int(command.Int("length")), !command.Bool("no-symbols"))
	if err != nil {
		return err
	}
	// The person asked for a password; it goes to the terminal, not a log.
	_, err = os.Stdout.WriteString(password + "\n")
	return err
}

func runPasswordsSettings(ctx context.Context, command *cli.Command) error {
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	var setup *client.PasswordsSetupView
	if command.IsSet("lock-after-minutes") {
		minutes := int(command.Int("lock-after-minutes"))
		if minutes < models.PasswordsLockAfterMinutesLeast || minutes > models.PasswordsLockAfterMinutesMost {
			return cmd.Usage(fmt.Sprintf("--lock-after-minutes is between %d and %d", models.PasswordsLockAfterMinutesLeast, models.PasswordsLockAfterMinutesMost))
		}
		setup, err = client.UpdatePasswordsSettings(ctx, connection, minutes)
	} else {
		setup, err = client.ReadPasswordsSetup(ctx, connection)
	}
	if err != nil {
		return cmd.Describe(command, err)
	}
	_, unlockedUntil, unlockErr := readPasswordsUnlock(command)
	if unlockErr != nil {
		return unlockErr
	}
	if command.Bool("json") {
		return cmd.PrintJSON(map[string]any{"setup": setup, "isUnlockedHere": !unlockedUntil.IsZero(), "unlockedUntil": nullableTime(unlockedUntil)})
	}
	if !setup.IsSetUp {
		fmt.Println("Passwords is not set up yet; 'teanode passwords setup' does it (or the Passwords page on the dashboard, or the TeaNode phone app)")
		return nil
	}
	here := "locked"
	if !unlockedUntil.IsZero() {
		here = "unlocked until " + unlockedUntil.Format("15:04")
	}
	return cmd.PrintFields([][2]string{
		{"set up", "yes"}, {"items", fmt.Sprint(setup.ItemCount)},
		{"lock after", cmd.CountWords(setup.LockAfterMinutes, "minute")}, {"this computer", here},
	})
}

// peopleWords is a count of people: 1 person, 3 people.
func peopleWords(count int) string {
	if count == 1 {
		return "1 person"
	}
	return fmt.Sprintf("%d people", count)
}

func nullableTime(moment time.Time) *time.Time {
	if moment.IsZero() {
		return nil
	}
	return &moment
}

func runPasswordsChangePassphrase(ctx context.Context, command *cli.Command) error {
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	if err := refuseWithoutPasswordsTap(ctx, command, connection, passwordsChangePassphraseTapSentence); err != nil {
		return err
	}
	setup, err := readSetUpPasswords(ctx, connection)
	if err != nil {
		return cmd.Describe(command, err)
	}
	var secret passwordsSecret
	if command.Bool("recovery-key") {
		secret.RecoveryKey, err = readRecoveryKey(command)
	} else {
		secret.Passphrase, err = readPassphrase(command)
	}
	if err != nil {
		return err
	}
	keys, err := unlockPasswords(ctx, connection, setup, secret)
	if err != nil {
		return cmd.Describe(command, err)
	}
	proof, _, err := secret.proof(setup)
	if err != nil {
		return err
	}
	newPassphrase, err := readNewPassphrase(command, "New Passwords passphrase: ")
	if err != nil {
		return err
	}
	salt, err := passwords.NewSalt()
	if err != nil {
		return err
	}
	passphraseKey, err := derivePassphraseKey(newPassphrase, salt, passwords.DefaultIterationCount)
	if err != nil {
		return err
	}
	accountKeyByPassphrase, passphraseProofHash, err := sealAccountKeyUnder(keys.AccountKey, passphraseKey)
	if err != nil {
		return err
	}
	if _, err := client.ChangePasswordsPassphrase(ctx, connection, &client.ChangePasswordsPassphraseInput{
		Proof: proof, IsRecoveryKey: secret.RecoveryKey != "", AccountKeyByPassphrase: accountKeyByPassphrase,
		PassphraseSalt: base64.StdEncoding.EncodeToString(salt), PassphraseIterationCount: passwords.DefaultIterationCount, PassphraseProofHash: passphraseProofHash,
	}); err != nil {
		return describeTapRequired(cmd.Describe(command, err), passwordsChangePassphraseTapSentence)
	}
	if command.Bool("json") {
		return cmd.PrintJSON(map[string]any{"isPassphraseChanged": true})
	}
	fmt.Println("the passphrase is changed; the old one no longer opens Passwords on this server, and your other devices ask for the new one when they lock")
	fmt.Println("your account key is not replaced, so a copy of the database from before this change still opens with the old passphrase")
	return nil
}

func runPasswordsNewRecoveryKey(ctx context.Context, command *cli.Command) error {
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	if err := refuseWithoutPasswordsTap(ctx, command, connection, passwordsNewRecoveryKeyTapSentence); err != nil {
		return err
	}
	setup, err := readSetUpPasswords(ctx, connection)
	if err != nil {
		return cmd.Describe(command, err)
	}
	passphrase, err := readPassphrase(command)
	if err != nil {
		return err
	}
	secret := passwordsSecret{Passphrase: passphrase}
	keys, err := unlockPasswords(ctx, connection, setup, secret)
	if err != nil {
		return cmd.Describe(command, err)
	}
	proof, _, err := secret.proof(setup)
	if err != nil {
		return err
	}
	recoveryKeyBytes, err := passwords.NewRecoveryKey()
	if err != nil {
		return err
	}
	recoveryKey, err := passwords.FormatRecoveryKey(recoveryKeyBytes)
	if err != nil {
		return err
	}
	accountKeyByRecoveryKey, recoveryKeyProofHash, err := sealAccountKeyUnder(keys.AccountKey, recoveryKeyBytes)
	if err != nil {
		return err
	}
	if _, err := client.ReplacePasswordsRecoveryKey(ctx, connection, &client.ReplacePasswordsRecoveryKeyInput{
		Proof: proof, AccountKeyByRecoveryKey: accountKeyByRecoveryKey, RecoveryKeyProofHash: recoveryKeyProofHash,
	}); err != nil {
		return describeTapRequired(cmd.Describe(command, err), passwordsNewRecoveryKeyTapSentence)
	}
	if command.Bool("json") {
		return cmd.PrintJSON(map[string]any{"recoveryKey": recoveryKey})
	}
	fmt.Println("Your new recovery key. It is shown only once, and the old one no longer opens Passwords on this server:")
	fmt.Println()
	fmt.Println("    " + recoveryKey)
	fmt.Println()
	fmt.Println("Keep it somewhere safe, away from this computer. Anyone who has it can open your passwords.")
	fmt.Println("Your account key is not replaced, so a copy of the database from before this change still opens with the old recovery key.")
	return nil
}

func runPasswordsErase(ctx context.Context, command *cli.Command) error {
	connection, err := cmd.OpenClient(command)
	if err != nil {
		return err
	}
	if err := refuseWithoutPasswordsTap(ctx, command, connection, passwordsEraseTapSentence); err != nil {
		return err
	}
	if err := cmd.Confirm(command, "This erases every item in Passwords, its shares and keys, and the passphrase and recovery key that open it, for you and for everyone you share with. "+
		"Nobody can get them back, not even whoever runs this server. If you have lost both your passphrase and your recovery key, this is the only way to start again."); err != nil {
		return err
	}
	if _, err := client.ErasePasswords(ctx, connection); err != nil {
		return describeTapRequired(cmd.Describe(command, err), passwordsEraseTapSentence)
	}
	_, _ = removePasswordsUnlock(command)
	if command.Bool("json") {
		return cmd.PrintJSON(map[string]any{"isErased": true})
	}
	fmt.Println("Passwords is erased")
	return nil
}

// sortedKeys are a map's keys in order, so that output does not change from
// one run to the next.
func sortedKeys[Value any](values map[string]Value) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
