// Package seed menyediakan data awal bobot otoritas domain untuk penilaian keaslian doksli.
package seed

import (
	"doksli-hunter/database/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func Run(db *gorm.DB) error {
	authorities := []model.DomainAuthority{
		{Domain: "nasa.gov", Category: "official", BaseWeight: 96},
		{Domain: "reuters.com", Category: "news", BaseWeight: 95},
		{Domain: "apnews.com", Category: "news", BaseWeight: 95},
		{Domain: "gettyimages.com", Category: "stock", BaseWeight: 94},
		{Domain: "bbc.com", Category: "news", BaseWeight: 92},
		{Domain: "imdb.com", Category: "official", BaseWeight: 92},
		{Domain: "wikimedia.org", Category: "official", BaseWeight: 92},
		{Domain: "nytimes.com", Category: "news", BaseWeight: 90},
		{Domain: "theguardian.com", Category: "news", BaseWeight: 90},
		{Domain: "shutterstock.com", Category: "stock", BaseWeight: 90},
		{Domain: "tmdb.org", Category: "official", BaseWeight: 90},
		{Domain: "istockphoto.com", Category: "stock", BaseWeight: 88},
		{Domain: "unsplash.com", Category: "stock", BaseWeight: 88},
		{Domain: "pexels.com", Category: "stock", BaseWeight: 88},
		{Domain: "alamy.com", Category: "stock", BaseWeight: 88},
		{Domain: "kompas.com", Category: "news", BaseWeight: 86},
		{Domain: "tempo.co", Category: "news", BaseWeight: 86},
		{Domain: "knowyourmeme.com", Category: "database", BaseWeight: 86},
		{Domain: "youtube.com", Category: "official", BaseWeight: 85},
		{Domain: "pixiv.net", Category: "database", BaseWeight: 85},
		{Domain: "anilist.co", Category: "database", BaseWeight: 85},
		{Domain: "vimeo.com", Category: "official", BaseWeight: 84},
		{Domain: "myanimelist.net", Category: "database", BaseWeight: 84},
		{Domain: "detik.com", Category: "news", BaseWeight: 82},
		{Domain: "flickr.com", Category: "official", BaseWeight: 82},
		{Domain: "danbooru.donmai.us", Category: "database", BaseWeight: 78},
		{Domain: "x.com", Category: "social", BaseWeight: 55},
		{Domain: "twitter.com", Category: "social", BaseWeight: 55},
		{Domain: "reddit.com", Category: "social", BaseWeight: 50},
		{Domain: "instagram.com", Category: "social", BaseWeight: 48},
		{Domain: "tiktok.com", Category: "social", BaseWeight: 45},
		{Domain: "tenor.com", Category: "aggregator", BaseWeight: 30},
		{Domain: "giphy.com", Category: "aggregator", BaseWeight: 30},
		{Domain: "kapwing.com", Category: "aggregator", BaseWeight: 22},
		{Domain: "pinterest.com", Category: "aggregator", BaseWeight: 20},
		{Domain: "9gag.com", Category: "aggregator", BaseWeight: 18},
		{Domain: "cheezburger.com", Category: "aggregator", BaseWeight: 18},
		{Domain: "imgflip.com", Category: "aggregator", BaseWeight: 16},
		{Domain: "ifunny.co", Category: "aggregator", BaseWeight: 15},
		{Domain: "memedroid.com", Category: "aggregator", BaseWeight: 15},
	}

	return db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "domain"}},
		DoNothing: true,
	}).Create(&authorities).Error
}
