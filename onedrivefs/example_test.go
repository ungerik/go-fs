package onedrivefs_test

import (
	"context"
	"fmt"
	"os"

	"golang.org/x/oauth2/clientcredentials"

	"unger.software/go-fs"
	"unger.software/go-fs/onedrivefs"
)

// ExampleNew connects to a SharePoint site's default document library using a
// Microsoft Entra ID app's client credentials and registers it so its files can
// also be addressed by URI.
//
// The example is compiled but not executed because it requires Entra ID credentials.
func ExampleNew() {
	ctx := context.Background()

	secret := os.Getenv("ONEDRIVE_CLIENT_SECRET")
	credentials := &clientcredentials.Config{
		ClientID:     "app-client-id",
		ClientSecret: secret,
		TokenURL:     "https://login.microsoftonline.com/my-tenant-id/oauth2/v2.0/token",
		Scopes:       []string{"https://graph.microsoft.com/.default"},
	}
	oneDriveFS, err := onedrivefs.New(ctx, "sites/my-site-id/drive", credentials.TokenSource(ctx), nil)
	if err != nil {
		panic(err)
	}
	defer oneDriveFS.Close() // also unregisters it

	if err := fs.Register(oneDriveFS); err != nil {
		panic(err)
	}

	// onedrive://<drive ID>/Invoices/2026/invoice-001.pdf
	invoice := oneDriveFS.RootDir().Join("Invoices", "2026", "invoice-001.pdf")
	data, err := invoice.ReadAll(ctx)
	if err != nil {
		panic(err)
	}
	fmt.Println(len(data))
}
