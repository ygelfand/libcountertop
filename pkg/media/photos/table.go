package photos

import (
	"fmt"

	"github.com/ygelfand/libcountertop/pkg/say"
	setting "github.com/ygelfand/libcountertop/pkg/settings"
	"github.com/ygelfand/libcountertop/pkg/settings/schema"
)

const (
	Group       setting.Group = "Photos"
	ImmichGroup setting.Group = "Immich"
	GoogleGroup setting.Group = "Google"
	SMBGroup    setting.Group = "SMB"
)

const (
	textMost = 1024
	listMost = 4096
)

type (
	Setting  = setting.Setting[schema.Photos]
	Table    = setting.Table[schema.Photos]
	Controls = setting.Controls[schema.Photos]
)

func NewTable() *Table {
	key := setting.Words(
		Setting{Name: "immich.key", Group: ImmichGroup, Icon: "mdi:key"},
		textMost,
		func(c *schema.Photos) *string { return &c.Immich.Key },
	)
	key.Kind = setting.Secret

	password := setting.Words(
		Setting{Name: "smb.password", Group: SMBGroup, Icon: "mdi:key"},
		textMost,
		func(c *schema.Photos) *string { return &c.SMB.Password },
	)
	password.Kind = setting.Secret
	// Credentials are not ordinary words: preserve leading/trailing spaces.
	password.Write = func(c *schema.Photos, v string) error {
		if len(v) > textMost {
			return fmt.Errorf("SMB password is too long")
		}
		c.SMB.Password = v
		return nil
	}

	rows := []Setting{
		setting.Words(
			Setting{Name: "smb.server", Group: SMBGroup, Icon: "mdi:server"},
			textMost,
			func(c *schema.Photos) *string { return &c.SMB.Server },
		),

		setting.Words(
			Setting{Name: "smb.port", Group: SMBGroup, Icon: "mdi:ethernet"},
			textMost,
			func(c *schema.Photos) *string { return &c.SMB.Port },
		),

		setting.Words(
			Setting{Name: "smb.share", Group: SMBGroup, Icon: "mdi:folder-network"},
			textMost,
			func(c *schema.Photos) *string { return &c.SMB.Share },
		),

		setting.Words(
			Setting{Name: "smb.directory", Group: SMBGroup, Icon: "mdi:folder"},
			textMost,
			func(c *schema.Photos) *string { return &c.SMB.Directory },
		),

		setting.Words(
			Setting{Name: "smb.domain", Group: SMBGroup, Icon: "mdi:domain"},
			textMost,
			func(c *schema.Photos) *string { return &c.SMB.Domain },
		),

		setting.Words(
			Setting{Name: "smb.username", Group: SMBGroup, Icon: "mdi:account"},
			textMost,
			func(c *schema.Photos) *string { return &c.SMB.Username },
		),

		password,
		setting.Flag(
			Setting{Name: "smb.recursive", Group: SMBGroup, Icon: "mdi:folder-multiple"},
			func(c *schema.Photos) *bool { return &c.SMB.Recursive },
		),
		setting.Flag(
			Setting{Name: "smb.shuffle", Group: SMBGroup, Icon: "mdi:shuffle"},
			func(c *schema.Photos) *bool { return &c.SMB.Shuffle },
		),

		setting.Flag(
			Setting{Name: "smb.enabled", Group: SMBGroup, Icon: "mdi:image-multiple"},
			func(c *schema.Photos) *bool { return &c.SMB.Enabled },
		),

		setting.Pick(
			Setting{Name: "app.every", Group: Group, Icon: "mdi:image-sync"},
			schema.PhotoAppSpans(),
			func(c *schema.Photos) *schema.Delay { return &c.AppEvery },
		),
		setting.Pick(
			Setting{Name: "app.fit", Group: Group, Icon: "mdi:fit-to-screen"},
			schema.PhotoFits(),
			func(c *schema.Photos) *schema.PhotoFit { return &c.AppFit },
		),
		setting.Pick(
			Setting{Name: "app.transition", Group: Group, Icon: "mdi:transition"},
			schema.PhotoTransitions(),
			func(c *schema.Photos) *schema.PhotoTransition { return &c.AppChange },
		),
		setting.Flag(
			Setting{Name: "immich.enabled", Group: ImmichGroup, Icon: "mdi:image-multiple"},
			func(c *schema.Photos) *bool { return &c.Immich.Enabled },
		),
		setting.Words(
			Setting{Name: "immich.server", Group: ImmichGroup, Icon: "mdi:server"},
			textMost,
			func(c *schema.Photos) *string { return &c.Immich.Server },
		),
		key,
		setting.Words(
			Setting{Name: "immich.albums", Group: ImmichGroup, Icon: "mdi:image-album"},
			listMost,
			func(c *schema.Photos) *string { return &c.Immich.Albums },
		),
		setting.Words(
			Setting{Name: "immich.tags", Group: ImmichGroup, Icon: "mdi:tag-multiple"},
			listMost,
			func(c *schema.Photos) *string { return &c.Immich.Tags },
		),
		setting.Words(
			Setting{Name: "immich.people", Group: ImmichGroup, Icon: "mdi:account-group"},
			listMost,
			func(c *schema.Photos) *string { return &c.Immich.People },
		),
		setting.Flag(
			Setting{Name: "immich.favorites", Group: ImmichGroup, Icon: "mdi:heart"},
			func(c *schema.Photos) *bool { return &c.Immich.Favorites },
		),
		setting.Flag(
			Setting{Name: "immich.memories", Group: ImmichGroup, Icon: "mdi:calendar-heart"},
			func(c *schema.Photos) *bool { return &c.Immich.Memories },
		),
		setting.Pick(
			Setting{Name: "immich.quality", Group: ImmichGroup, Icon: "mdi:quality-high"},
			schema.ImmichQualities(),
			func(c *schema.Photos) *schema.ImmichQuality { return &c.Immich.Quality },
		),
		setting.Flag(
			Setting{Name: "google.enabled", Group: GoogleGroup, Icon: "mdi:google-photos"},
			func(c *schema.Photos) *bool { return &c.Google.Enabled },
		),
	}
	for i := range schema.GoogleAlbums {
		album := func(c *schema.Photos) *schema.GoogleAlbum { return &c.Google.Albums[i] }
		name := fmt.Sprintf("google.album%d", i+1)
		rows = append(rows,
			setting.Words(
				Setting{Name: name, Group: GoogleGroup, Icon: "mdi:link-variant"},
				textMost,
				func(c *schema.Photos) *string { return &album(c).URL },
			),
			setting.Count(Setting{
				Name: name + ".weight", Group: GoogleGroup, Icon: "mdi:scale-balance",
				Min: 0, Max: schema.GoogleWeightMost, Slider: true,
			}, func(c *schema.Photos) *int { return &album(c).Weight }),
		)
	}
	return setting.NewTable("photos", []setting.Group{Group, ImmichGroup, GoogleGroup, SMBGroup}, rows,
		setting.Messages{Text: say.T, Missing: say.Missing})
}
