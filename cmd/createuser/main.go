// Command createuser makes an account in an org, adds an existing account to
// another org, removes one from an org, or resets one account's password. It
// never overwrites an existing account unless -reset is given, and never
// deletes an account.
package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/google/uuid"
	_ "github.com/joho/godotenv/autoload"
	"golang.org/x/term"

	"pipeline/internal/auth"
	"pipeline/internal/database"
)

type options struct {
	email, org, role string
	reset, join      bool
	remove           bool
}

func main() {
	var o options
	flag.StringVar(&o.email, "email", "", "login email (required)")
	flag.StringVar(&o.org, "org", "", "org id, from createorg (required to create or join)")
	flag.StringVar(&o.role, "role", "", "owner or member (default: owner for an org with no owner, else member; -join keeps an existing role)")
	flag.BoolVar(&o.reset, "reset", false, "change this existing account's password; no org needed")
	flag.BoolVar(&o.join, "join", false, "add this existing account to -org; no password asked")
	flag.BoolVar(&o.remove, "remove", false, "take this account out of -org, as the members screen does: ends its sessions there and revokes the API tokens it made there; no password asked; refuses the org's last owner; not with -reset, -join or -role")
	flag.Parse()
	if err := run(o); err != nil {
		fmt.Fprintln(os.Stderr, "createuser:", err)
		os.Exit(1)
	}
}

// validate checks the flags against each other, before anything is read or opened.
func validate(o options) error {
	if o.email == "" {
		return errors.New("-email is required")
	}
	if o.reset && o.join {
		return errors.New("use -reset or -join, not both")
	}
	if o.remove && (o.reset || o.join || o.role != "") {
		return errors.New("-remove cannot be combined with -reset, -join or -role")
	}
	return nil
}

func run(o options) error {
	if err := validate(o); err != nil {
		return err
	}
	var org uuid.UUID
	if !o.reset {
		var err error
		if org, err = uuid.Parse(o.org); err != nil {
			return errors.New("-org must be an org id (run createorg first)")
		}
	}
	ctx := context.Background()
	password := ""
	if !o.join && !o.remove {
		var err error
		if password, err = readPassword(); err != nil {
			return err
		}
	}
	db, err := database.Open(ctx, database.ConfigFromEnv().DSN())
	if err != nil {
		return err
	}
	defer db.Close()
	svc := auth.New(db)

	switch {
	case o.remove:
		return removeFromOrg(ctx, svc, o.email, org, os.Stdout)
	case o.reset:
		if err := svc.SetPassword(ctx, o.email, password); err != nil {
			return err
		}
		fmt.Println("Password changed. That account was signed out everywhere.")
	case o.join:
		id, err := svc.UserByEmail(ctx, o.email)
		if err != nil {
			return err
		}
		role := o.role
		if role == "" {
			// No -role: never change a role someone already has.
			if have, err := svc.RoleIn(ctx, id, org); err == nil {
				fmt.Println("Already in the org as", have+"; role unchanged. Pass -role to change it.")
				return nil
			}
			if role, err = defaultRole(ctx, svc, org); err != nil {
				return err
			}
		}
		if err := svc.AddMember(ctx, id, org, role); err != nil {
			return err
		}
		fmt.Println("Added to the org as", role+".")
	default:
		role := o.role
		if role == "" {
			var err error
			if role, err = defaultRole(ctx, svc, org); err != nil {
				return err
			}
		}
		_, err := svc.CreateUserInOrg(ctx, o.email, password, org, role)
		if errors.Is(err, auth.ErrUserExists) {
			return errors.New("that email already has an account; use -join to add it to an org or -reset to change its password")
		}
		if err != nil {
			return err
		}
		fmt.Println("Account created in the org as", role+".")
	}
	return nil
}

// removeFromOrg is the members screen's removal, run from the command line: it
// goes through the same service method, so sessions and tokens behave the same.
// The account itself is never deleted.
func removeFromOrg(ctx context.Context, svc *auth.Service, email string, org uuid.UUID, out io.Writer) error {
	id, err := svc.UserByEmail(ctx, email)
	if errors.Is(err, auth.ErrNoUser) {
		return errors.New("no account with that email")
	}
	if err != nil {
		return err
	}
	revoked, err := svc.RemoveMember(ctx, org, id)
	if errors.Is(err, auth.ErrNotMember) {
		return errors.New("that account is not in that org")
	}
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Removed %s from the org. Their sessions there are moved to another org or ended.\n", strings.TrimSpace(email))
	fmt.Fprintf(out, "Revoked %d API token(s) they made in this org. Tokens with an unknown maker are never touched; check the Tokens page.\n", revoked)
	rest, err := svc.OrgsOf(ctx, id)
	if err != nil {
		return err
	}
	if len(rest) == 0 {
		fmt.Fprintln(out, "That account is in no other org, so it still exists but cannot log in. Use -join to add it to an org again.")
	} else {
		fmt.Fprintf(out, "The account is still in %d other org(s).\n", len(rest))
	}
	return nil
}

// defaultRole is owner for an org that has none, so the first account of a new
// org can manage it, and member after that.
func defaultRole(ctx context.Context, svc *auth.Service, org uuid.UUID) (string, error) {
	has, err := svc.HasOwner(ctx, org)
	if err != nil {
		return "", err
	}
	if has {
		return auth.RoleMember, nil
	}
	return auth.RoleOwner, nil
}

// readPassword prompts without echo on a terminal, else reads a line of stdin.
// There is no flag for it, which would leave it in shell history.
func readPassword() (string, error) {
	fd := int(os.Stdin.Fd())
	if !term.IsTerminal(fd) {
		return firstLine(os.Stdin)
	}
	fmt.Fprint(os.Stderr, "Password: ")
	b, err := term.ReadPassword(fd)
	fmt.Fprintln(os.Stderr)
	return string(b), err
}

func firstLine(r io.Reader) (string, error) {
	line, err := bufio.NewReader(r).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	return strings.TrimRight(line, "\r\n"), nil
}
