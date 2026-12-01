// agentctl is the operator tool: PKI, database migration, tenants, devices,
// sample data and per-tenant stats.
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"agentlayer/internal/db"
	"agentlayer/internal/pki"
	"agentlayer/internal/seed"
	"agentlayer/internal/tally"
	"agentlayer/internal/web"
)

const usage = `agentctl <command> [flags]

  pki init      -dir certs -hosts localhost,127.0.0.1
  pki device    -dir certs -id <device-id> [-days 90]
  db migrate    (ADMIN_DATABASE_URL; sets ingest_app/query_app passwords from INGEST_DB_PASSWORD/QUERY_DB_PASSWORD)
  tenant add    -name "Acme Pvt Ltd"                         (ADMIN_DATABASE_URL)
  device add    -tenant <uuid> -id <device-id> -cert <pem>   (ADMIN_DATABASE_URL)
  device revoke -id <device-id>                              (ADMIN_DATABASE_URL)
  user add      -tenant <uuid> -email a@b.c -name "Priya" -role owner|accountant|viewer   (USER_PASSWORD, ADMIN_DATABASE_URL)
  settings set  -tenant <uuid> [-show-ai-cost] [-budget-usd 2]                      (ADMIN_DATABASE_URL)
  seed          -tally http://127.0.0.1:9000 -company "Agent Demo Pvt Ltd" [-from 2026-04-01 -to 2026-11-30 -educational -per-day 1]
  stats         -tenant <uuid>                               (QUERY_DATABASE_URL, low-privilege role)
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	ctx := context.Background()
	cmd, args := os.Args[1], os.Args[2:]
	if (cmd == "pki" || cmd == "db" || cmd == "tenant" || cmd == "device" || cmd == "user" || cmd == "settings") && len(args) > 0 {
		cmd, args = cmd+" "+args[0], args[1:]
	}
	var err error
	switch cmd {
	case "pki init":
		fs := flag.NewFlagSet(cmd, flag.ExitOnError)
		dir := fs.String("dir", "certs", "output directory")
		hosts := fs.String("hosts", "localhost,127.0.0.1", "server certificate hostnames/IPs")
		_ = fs.Parse(args)
		if err = pki.Init(*dir, strings.Split(*hosts, ",")); err == nil {
			fmt.Println("created", *dir+"/ca.pem", *dir+"/server.pem (keys are 0600)")
		}
	case "pki device":
		fs := flag.NewFlagSet(cmd, flag.ExitOnError)
		dir := fs.String("dir", "certs", "certs directory")
		id := fs.String("id", "", "device id (lowercase, e.g. acme-tally-01)")
		days := fs.Int("days", 90, "validity in days")
		_ = fs.Parse(args)
		var fp string
		if fp, err = pki.IssueDevice(*dir, *id, time.Duration(*days)*24*time.Hour); err == nil {
			fmt.Printf("device cert: %s/device-%s.pem\nsha256: %s\n", *dir, *id, fp)
		}
	case "db migrate":
		err = withAdmin(ctx, func(c *pgx.Conn) error {
			if _, err := c.Exec(ctx, db.Schema); err != nil {
				return err
			}
			for role, env := range map[string]string{"ingest_app": "INGEST_DB_PASSWORD", "query_app": "QUERY_DB_PASSWORD", "web_app": "WEB_DB_PASSWORD"} {
				if pw := os.Getenv(env); pw != "" {
					if _, err := c.Exec(ctx, fmt.Sprintf("ALTER ROLE %s PASSWORD %s", role, quoteLiteral(pw))); err != nil {
						return err
					}
				}
			}
			fmt.Println("schema applied")
			return nil
		})
	case "tenant add":
		fs := flag.NewFlagSet(cmd, flag.ExitOnError)
		name := fs.String("name", "", "tenant name")
		_ = fs.Parse(args)
		err = withAdmin(ctx, func(c *pgx.Conn) error {
			var id string
			if err := c.QueryRow(ctx, `INSERT INTO app.tenants (name) VALUES ($1) RETURNING id`, *name).Scan(&id); err != nil {
				return err
			}
			fmt.Println(id)
			return nil
		})
	case "device add":
		fs := flag.NewFlagSet(cmd, flag.ExitOnError)
		tenant := fs.String("tenant", "", "tenant uuid")
		id := fs.String("id", "", "device id")
		cert := fs.String("cert", "", "device certificate PEM")
		_ = fs.Parse(args)
		err = withAdmin(ctx, func(c *pgx.Conn) error {
			fp, err := pki.Fingerprint(*cert)
			if err != nil {
				return err
			}
			if cn, _ := pki.CommonName(*cert); cn != *id {
				return fmt.Errorf("certificate CN %q does not match -id %q", cn, *id)
			}
			_, err = c.Exec(ctx, `INSERT INTO app.devices (id, tenant_id, cert_sha256) VALUES ($1, $2, $3)`, *id, *tenant, fp)
			if err == nil {
				fmt.Println("registered", *id, "sha256", fp)
			}
			return err
		})
	case "device revoke":
		fs := flag.NewFlagSet(cmd, flag.ExitOnError)
		id := fs.String("id", "", "device id")
		_ = fs.Parse(args)
		err = withAdmin(ctx, func(c *pgx.Conn) error {
			tag, err := c.Exec(ctx, `UPDATE app.devices SET revoked_at = now() WHERE id = $1 AND revoked_at IS NULL`, *id)
			if err == nil {
				fmt.Println("revoked", tag.RowsAffected(), "device(s)")
			}
			return err
		})
	case "user add":
		fs := flag.NewFlagSet(cmd, flag.ExitOnError)
		tenant := fs.String("tenant", "", "tenant uuid")
		email := fs.String("email", "", "login email")
		name := fs.String("name", "", "display name")
		role := fs.String("role", "accountant", "owner | accountant | viewer")
		_ = fs.Parse(args)
		pw := os.Getenv("USER_PASSWORD")
		if len(pw) < 10 {
			err = fmt.Errorf("set USER_PASSWORD (at least 10 characters)")
			break
		}
		err = withAdmin(ctx, func(c *pgx.Conn) error {
			h, err := web.HashPassword(pw)
			if err != nil {
				return err
			}
			_, err = c.Exec(ctx, `INSERT INTO app.users (tenant_id, email, name, role, pw_hash) VALUES ($1, lower($2), $3, $4, $5)`, *tenant, *email, *name, *role, h)
			if err == nil {
				fmt.Println("user", *email, "added as", *role)
			}
			return err
		})
	case "settings set":
		fs := flag.NewFlagSet(cmd, flag.ExitOnError)
		tenant := fs.String("tenant", "", "tenant uuid")
		showCost := fs.Bool("show-ai-cost", false, "show AI cost to this tenant's owners")
		budget := fs.Float64("budget-usd", 2, "monthly AI budget in USD (agent tier pauses when reached)")
		_ = fs.Parse(args)
		err = withAdmin(ctx, func(c *pgx.Conn) error {
			_, err := c.Exec(ctx, `INSERT INTO app.tenant_settings (tenant_id, show_ai_cost, monthly_ai_budget_usd) VALUES ($1, $2, $3)
				ON CONFLICT (tenant_id) DO UPDATE SET show_ai_cost = EXCLUDED.show_ai_cost, monthly_ai_budget_usd = EXCLUDED.monthly_ai_budget_usd`, *tenant, *showCost, *budget)
			if err == nil {
				fmt.Println("settings saved")
			}
			return err
		})
	case "seed":
		err = runSeed(ctx, args)
	case "stats":
		err = runStats(ctx, args)
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func withAdmin(ctx context.Context, f func(*pgx.Conn) error) error {
	dsn := os.Getenv("ADMIN_DATABASE_URL")
	if dsn == "" {
		return fmt.Errorf("ADMIN_DATABASE_URL is required")
	}
	c, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer c.Close(ctx)
	return f(c)
}

func quoteLiteral(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func runSeed(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("seed", flag.ExitOnError)
	url := fs.String("tally", "http://127.0.0.1:9000", "Tally URL")
	company := fs.String("company", "Agent Demo Pvt Ltd", "company name, exactly as in Tally")
	from := fs.String("from", "2026-04-01", "first voucher date")
	to := fs.String("to", time.Now().Format("2006-01-02"), "last voucher date")
	educational := fs.Bool("educational", true, "only use dates Educational Mode accepts")
	perDay := fs.Int("per-day", 1, "volume multiplier (for load tests)")
	inventory := fs.Bool("inventory", true, "add stock items and item lines (turn off if real Tally rejects item lines in accounting view)")
	_ = fs.Parse(args)
	f, err := time.Parse("2006-01-02", *from)
	if err != nil {
		return err
	}
	t, err := time.Parse("2006-01-02", *to)
	if err != nil {
		return err
	}
	plan := seed.Generate(f, t, *educational, *perDay, 42, *inventory)
	fmt.Printf("plan: %d ledgers, %d vouchers\n", len(plan.Ledgers), len(plan.Vouchers))
	rep, err := seed.Apply(ctx, tally.New(*url), *company, plan, 50, slog.New(slog.NewTextHandler(os.Stderr, nil)))
	fmt.Printf("ledgers created %d (already there %d), vouchers created %d (already there %d)\n",
		rep.LedgersCreated, rep.LedgersSkipped, rep.VouchersCreated, rep.VouchersSkipped)
	return err
}

// runStats connects as the read-only query role and shows what RLS lets the
// given tenant see. With no tenant set it must see nothing.
func runStats(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("stats", flag.ExitOnError)
	tenant := fs.String("tenant", "", "tenant uuid ('' to prove an unscoped session sees nothing)")
	_ = fs.Parse(args)
	dsn := os.Getenv("QUERY_DATABASE_URL")
	if dsn == "" {
		return fmt.Errorf("QUERY_DATABASE_URL is required")
	}
	c, err := pgx.Connect(ctx, dsn)
	if err != nil {
		return err
	}
	defer c.Close(ctx)
	tx, err := c.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if *tenant != "" {
		if _, err := tx.Exec(ctx, `SELECT set_config('app.tenant_id', $1, true)`, *tenant); err != nil {
			return err
		}
	}
	rows, err := tx.Query(ctx, `SELECT c.name, r.kind, count(*) FILTER (WHERE r.deleted_at IS NULL), count(*) FILTER (WHERE r.deleted_at IS NOT NULL)
		FROM app.records r JOIN app.companies c ON c.tenant_id = r.tenant_id AND c.guid = r.company_guid
		GROUP BY 1, 2 ORDER BY 1, 2`)
	if err != nil {
		return err
	}
	n := 0
	for rows.Next() {
		var name, kind string
		var live, deleted int
		if err := rows.Scan(&name, &kind, &live, &deleted); err != nil {
			return err
		}
		fmt.Printf("%-24s %-10s live=%-5d deleted=%d\n", name, kind, live, deleted)
		n++
	}
	if n == 0 {
		fmt.Println("(no rows visible)")
	}
	return rows.Err()
}
