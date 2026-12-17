package authcmd

import (
	"fmt"
	"time"

	"github.com/bitmagnet-ng/bitmagnet-ng/internal/auth"
	"github.com/bitmagnet-ng/bitmagnet-ng/internal/lazy"
	"github.com/jedib0t/go-pretty/v6/table"
	"github.com/urfave/cli/v2"
	"go.uber.org/fx"
)

const (
	flagUsername = "username"
	flagRole     = "role"
)

type Params struct {
	fx.In
	Auth lazy.Lazy[auth.Service]
}

type Result struct {
	fx.Out
	Command *cli.Command `group:"commands"`
}

func New(p Params) (Result, error) {
	cmd := &cli.Command{
		Name:  "auth",
		Usage: "Manage authentication users and API keys",
		Subcommands: []*cli.Command{
			{
				Name:  "create-user",
				Usage: "Create a new user",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: flagUsername, Required: true},
					&cli.StringFlag{Name: "password", Required: true},
					&cli.StringFlag{Name: flagRole, Value: auth.RoleAdmin.String()},
				},
				Action: func(ctx *cli.Context) error {
					svc, err := p.Auth.Get()
					if err != nil {
						return err
					}

					role, err := auth.ParseRole(ctx.String(flagRole))
					if err != nil {
						return err
					}

					user, err := svc.CreateUser(ctx.Context, auth.CreateUserInput{
						Username: ctx.String(flagUsername),
						Password: ctx.String("password"),
						Role:     role,
					})
					if err != nil {
						return err
					}

					_, _ = fmt.Fprintf(
						ctx.App.Writer,
						"Created user %q (id=%s, role=%s)\n",
						user.Username,
						user.ID,
						user.Role,
					)

					return nil
				},
			},
			{
				Name:  "list-users",
				Usage: "List configured users",
				Action: func(ctx *cli.Context) error {
					svc, err := p.Auth.Get()
					if err != nil {
						return err
					}

					users, err := svc.ListUsers(ctx.Context)
					if err != nil {
						return err
					}

					tw := table.NewWriter()
					tw.SetOutputMirror(ctx.App.Writer)
					tw.AppendHeader(table.Row{"ID", "Username", "Role", "Enabled", "Created"})

					for _, u := range users {
						tw.AppendRow(table.Row{
							u.ID,
							u.Username,
							u.Role,
							u.Enabled,
							u.CreatedAt.Format(time.RFC3339),
						})
					}

					tw.Render()

					return nil
				},
			},
			{
				Name:  "set-password",
				Usage: "Reset a user's password",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: flagUsername, Required: true},
					&cli.StringFlag{Name: "password", Required: true},
				},
				Action: func(ctx *cli.Context) error {
					svc, err := p.Auth.Get()
					if err != nil {
						return err
					}

					if err := svc.SetPasswordByUsername(
						ctx.Context,
						ctx.String(flagUsername),
						ctx.String("password"),
					); err != nil {
						return err
					}

					_, _ = fmt.Fprintf(
						ctx.App.Writer,
						"Updated password for %q\n",
						ctx.String(flagUsername),
					)

					return nil
				},
			},
			{
				Name:  "set-role",
				Usage: "Change a user's role ('read_only' or 'admin')",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: flagUsername, Required: true},
					&cli.StringFlag{Name: flagRole, Required: true},
				},
				Action: func(ctx *cli.Context) error {
					svc, err := p.Auth.Get()
					if err != nil {
						return err
					}

					role, err := auth.ParseRole(ctx.String(flagRole))
					if err != nil {
						return err
					}

					u, err := svc.GetUserByUsername(ctx.Context, ctx.String(flagUsername))
					if err != nil {
						return err
					}

					updated, err := svc.UpdateUser(ctx.Context, auth.UpdateUserInput{
						ID:   u.ID,
						Role: &role,
					})
					if err != nil {
						return err
					}

					_, _ = fmt.Fprintf(
						ctx.App.Writer,
						"Updated %q role to %s\n",
						updated.Username,
						updated.Role,
					)

					return nil
				},
			},
			{
				Name:  "delete-user",
				Usage: "Delete a user",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: flagUsername, Required: true},
				},
				Action: func(ctx *cli.Context) error {
					svc, err := p.Auth.Get()
					if err != nil {
						return err
					}

					u, err := svc.GetUserByUsername(ctx.Context, ctx.String(flagUsername))
					if err != nil {
						return err
					}

					if err := svc.DeleteUser(ctx.Context, u.ID); err != nil {
						return err
					}

					_, _ = fmt.Fprintf(ctx.App.Writer, "Deleted user %q\n", u.Username)

					return nil
				},
			},
			{
				Name:  "create-api-key",
				Usage: "Create an API key for a user",
				Flags: []cli.Flag{
					&cli.StringFlag{Name: flagUsername, Required: true},
					&cli.StringFlag{Name: "name", Required: true},
					&cli.StringFlag{Name: flagRole, Value: auth.RoleReadOnly.String()},
				},
				Action: func(ctx *cli.Context) error {
					svc, err := p.Auth.Get()
					if err != nil {
						return err
					}

					role, err := auth.ParseRole(ctx.String(flagRole))
					if err != nil {
						return err
					}

					u, err := svc.GetUserByUsername(ctx.Context, ctx.String(flagUsername))
					if err != nil {
						return err
					}

					res, err := svc.CreateAPIKey(
						ctx.Context,
						auth.Identity{
							Authenticated: true,
							AuthMethod:    "cli",
							UserID:        u.ID,
							Username:      u.Username,
							Role:          u.Role,
						},
						auth.CreateAPIKeyInput{
							Name: ctx.String("name"),
							Role: role,
						},
					)
					if err != nil {
						return err
					}

					_, _ = fmt.Fprintf(
						ctx.App.Writer,
						"Created API key %q (role=%s, prefix=%s):\n%s\n",
						res.APIKey.Name,
						res.APIKey.Role,
						res.APIKey.KeyPrefix,
						res.Token,
					)

					return nil
				},
			},
		},
	}

	return Result{Command: cmd}, nil
}
