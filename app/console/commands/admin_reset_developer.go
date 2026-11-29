package commands

import (
	"context"
	"fmt"
	"strings"

	"github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/console/command"

	appfacades "goravel/app/facades"
	"goravel/app/models"
	"goravel/app/services"
)

// AdminResetDeveloper rotates the hidden developer admin password for one tenant
// (or the default DB when tenancy is off). The plain password is printed once.
//
//	go run . artisan admin:reset-developer --tenant=demo
//	go run . artisan admin:reset-developer --tenant=demo --password='YourStrong!Pass1'
type AdminResetDeveloper struct{}

func (r *AdminResetDeveloper) Signature() string {
	return "admin:reset-developer"
}

func (r *AdminResetDeveloper) Description() string {
	return "Reset the developer admin password (random by default; prints once; revokes tokens)"
}

func (r *AdminResetDeveloper) Extend() command.Extend {
	return command.Extend{
		Category: "admin",
		Flags: []command.Flag{
			TenantScopeFlag(),
			&command.StringFlag{
				Name:    "password",
				Aliases: []string{"p"},
				Usage:   "optional explicit password; omit to generate a random complex one",
			},
			&command.StringFlag{
				Name:  "username",
				Value: "developer",
				Usage: "developer username to reset (default: developer)",
			},
		},
	}
}

func (r *AdminResetDeveloper) Handle(ctx console.Context) error {
	username := strings.TrimSpace(ctx.Option("username"))
	if username == "" {
		username = "developer"
	}
	explicit := ctx.Option("password")

	return RunTenantScopedRequire(ctx, func(tenant *models.Tenant, bound context.Context) error {
		plain, err := resetDeveloperPassword(bound, username, explicit)
		if err != nil {
			return err
		}
		label := "default"
		if tenant != nil {
			label = tenant.Code
		}
		ctx.Success(fmt.Sprintf("developer password reset for tenant=%s username=%s", label, username))
		ctx.Warning("Store this password now; it will not be shown again:")
		ctx.Line("")
		ctx.Line(plain)
		ctx.Line("")
		return nil
	})
}

func resetDeveloperPassword(bound context.Context, username, explicitPassword string) (string, error) {
	var admin models.Admin
	if err := appfacades.OrmQuery(bound).Where("username", username).First(&admin); err != nil || admin.ID == 0 {
		return "", fmt.Errorf("admin username %q not found", username)
	}

	plain := strings.TrimSpace(explicitPassword)
	if plain == "" {
		generated, err := services.GenerateComplexPasswordForPolicy(0, services.ResolvePasswordPolicy(bound))
		if err != nil {
			return "", err
		}
		plain = generated
	}

	if err := services.NewAdminServiceImpl(bound).ResetPassword(admin.ID, plain); err != nil {
		return "", err
	}
	// CLI operator just chose/received the password; do not force another change on login.
	if _, err := appfacades.OrmQuery(bound).Model(&admin).Update("must_change_password", 0); err != nil {
		return "", fmt.Errorf("clear must_change_password: %w", err)
	}
	return plain, nil
}
