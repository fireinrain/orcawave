package dto

import (
	"strconv"
	"strings"

	"orcawave/internal/api"
)

type Work struct {
	ID          string         `json:"id"`
	NumericID   int            `json:"numericId"`
	Title       string         `json:"title"`
	Circle      string         `json:"circle"`
	CircleID    string         `json:"circleId"`
	VAs         []string       `json:"vas"`
	Tags        []string       `json:"tags"`
	CoverURL    string         `json:"coverUrl"`
	ReleaseDate string         `json:"releaseDate"`
	CreateDate  string         `json:"createDate"`
	DurationSec int            `json:"durationSec"`
	HasSubtitle bool           `json:"hasSubtitle"`
	Rating      float64        `json:"rating"`
	RateCount   int            `json:"rateCount"`
	MyRating    float64        `json:"myRating"`
	ReviewCount int            `json:"reviewCount"`
	DLCount     int            `json:"dlCount"`
	Price       int            `json:"price"`
	AgeCategory string         `json:"ageCategory"`
	SourceType  string         `json:"sourceType"`
	NSFW        bool           `json:"nsfw"`
	WorkNo      string         `json:"workNo"`
	TagRefs     []TaxonomyItem `json:"tagRefs"`
	VAItems     []TaxonomyItem `json:"vaItems"`
	Rank        []RankEntry    `json:"rank"`
	Editions    []EditionEntry `json:"editions"`
	// Progress 与 ReviewText 只在 /api/review 返回的作品上带值，
	// 其余列表来源为空串，前端据此判断是否需要显示我的标记。
	Progress      string `json:"progress"`
	ProgressLabel string `json:"progressLabel"`
	ReviewText    string `json:"reviewText"`
}

// RankEntry 是作品在榜单中的名次，来源为上游 work 详情的 rank[] 字段。
// 上游没有独立榜单端点，只有详情里带这个数组，因此这里只做透传。
type RankEntry struct {
	Term     string `json:"term"`
	Category string `json:"category"`
	Rank     int    `json:"rank"`
	RankDate string `json:"rankDate"`
}

// EditionEntry 描述作品的语言版本，前端据此提供版本切换入口。
type EditionEntry struct {
	Lang   string `json:"lang"`
	Label  string `json:"label"`
	WorkNo string `json:"workNo"`
}

type Track struct {
	ID            string  `json:"id"`
	WorkID        string  `json:"workId"`
	Index         int     `json:"index"`
	Title         string  `json:"title"`
	DurationSec   float64 `json:"durationSec"`
	MediaURL      string  `json:"mediaUrl"`
	LowQualityURL string  `json:"lowQualityUrl"`
	DownloadURL   string  `json:"downloadUrl"`
	SubtitleURL   string  `json:"subtitleUrl"`
	Variant       string  `json:"variant"`
	Size          int64   `json:"size"`
}

type Page struct {
	Works      []Work `json:"works"`
	Page       int    `json:"page"`
	PageSize   int    `json:"pageSize"`
	TotalCount int    `json:"totalCount"`
	HasMore    bool   `json:"hasMore"`
}

// TaxonomyItem is the flattened shape shared by tags, circles and voice actors,
// so the frontend can render the three category lists with one component.
type TaxonomyItem struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Count int    `json:"count"`
	Kind  string `json:"kind"`
}

func TagsFromAPI(tags []api.Tag, lang string) []TaxonomyItem {
	out := make([]TaxonomyItem, 0, len(tags))
	for _, t := range tags {
		out = append(out, TaxonomyItem{
			ID: strconv.Itoa(t.ID), Name: t.Display(lang), Count: t.Count, Kind: api.CategoryTag,
		})
	}
	return out
}

func CirclesFromAPI(circles []api.Circle, lang string) []TaxonomyItem {
	out := make([]TaxonomyItem, 0, len(circles))
	for _, c := range circles {
		out = append(out, TaxonomyItem{
			ID: strconv.Itoa(c.ID), Name: c.Display(lang), Count: c.Count, Kind: api.CategoryCircle,
		})
	}
	return out
}

func VAsFromAPI(vas []api.VA, lang string) []TaxonomyItem {
	out := make([]TaxonomyItem, 0, len(vas))
	for _, v := range vas {
		out = append(out, TaxonomyItem{
			ID: v.ID, Name: v.Display(lang), Count: v.Count, Kind: api.CategoryVA,
		})
	}
	return out
}

func WorkFromAPI(c *api.Client, w api.Work, lang string) Work {
	tags := make([]string, 0, len(w.Tags))
	for _, t := range w.Tags {
		tags = append(tags, t.Display(lang))
	}
	vas := make([]string, 0, len(w.VAs))
	vaItems := make([]TaxonomyItem, 0, len(w.VAs))
	for _, v := range w.VAs {
		if n := strings.TrimSpace(v.Name); n != "" {
			vas = append(vas, n)
		}
		if id := strings.TrimSpace(v.ID); id != "" {
			vaItems = append(vaItems, TaxonomyItem{
				ID: id, Name: v.Display(lang), Count: v.Count, Kind: api.CategoryVA,
			})
		}
	}
	tagRefs := make([]TaxonomyItem, 0, len(w.Tags))
	for _, t := range w.Tags {
		tagRefs = append(tagRefs, TaxonomyItem{
			ID: strconv.Itoa(t.ID), Name: t.Display(lang), Count: t.Count, Kind: api.CategoryTag,
		})
	}
	circleID := ""
	if w.CircleID > 0 {
		circleID = strconv.Itoa(w.CircleID)
	}
	rank := make([]RankEntry, 0, len(w.Rank))
	for _, r := range w.Rank {
		rank = append(rank, RankEntry{
			Term: r.Term, Category: r.Category, Rank: r.Rank, RankDate: r.RankDate,
		})
	}
	editions := make([]EditionEntry, 0, len(w.LanguageEditions))
	for _, e := range w.LanguageEditions {
		no := strings.TrimSpace(e.WorkNo)
		if no == "" {
			continue
		}
		editions = append(editions, EditionEntry{
			Lang: e.Lang, Label: e.Label, WorkNo: strings.ToUpper(no),
		})
	}
	return Work{
		ID:            w.WorkNo(),
		NumericID:     w.ID,
		Title:         w.Title,
		Circle:        w.CircleName(),
		CircleID:      circleID,
		VAs:           vas,
		Tags:          tags,
		CoverURL:      c.CoverURL(w, "240x240"),
		ReleaseDate:   w.Release,
		CreateDate:    w.CreateDate,
		DurationSec:   w.DurationSeconds(),
		HasSubtitle:   w.HasSubtitle,
		Rating:        w.RateAverage,
		RateCount:     w.RateCount,
		MyRating:      w.UserRating,
		ReviewCount:   w.ReviewCount,
		DLCount:       w.DLCount,
		Price:         w.Price,
		AgeCategory:   w.AgeCategory,
		SourceType:    w.SourceType,
		NSFW:          w.NSFW,
		WorkNo:        w.WorkNo(),
		TagRefs:       tagRefs,
		VAItems:       vaItems,
		Rank:          rank,
		Editions:      editions,
		Progress:      w.Progress,
		ProgressLabel: api.ProgressLabel(w.Progress),
		ReviewText:    w.ReviewText,
	}
}

func PageFromAPI(c *api.Client, p api.Page, lang string) Page {
	works := make([]Work, 0, len(p.Works))
	for _, w := range p.Works {
		works = append(works, WorkFromAPI(c, w, lang))
	}
	return Page{
		Works:      works,
		Page:       p.Pagination.CurrentPage,
		PageSize:   p.Pagination.PageSize,
		TotalCount: p.Pagination.TotalCount,
		HasMore:    p.Pagination.HasMore(),
	}
}

func TracksFromAPI(workID string, tracks []api.FlatTrack) []Track {
	out := make([]Track, 0, len(tracks))
	for _, t := range tracks {
		row := Track{
			ID:            t.Node.Hash,
			WorkID:        workID,
			Index:         t.Index,
			Title:         t.DisplayTitle,
			DurationSec:   t.Node.Duration,
			MediaURL:      t.Node.MediaStreamURL,
			LowQualityURL: t.Node.StreamLowURL,
			DownloadURL:   t.Node.MediaDownloadURL,
			Size:          t.Node.Size,
			Variant:       variantOf(t.Ext),
		}
		if len(t.Subtitles) > 0 {
			row.SubtitleURL = t.Subtitles[0].MediaStreamURL
		}
		out = append(out, row)
	}
	return out
}

func variantOf(ext string) string {
	switch ext {
	case ".flac", ".wav":
		return "lossless"
	default:
		return "lossy"
	}
}

// Playlist mirrors the upstream playlist model for the UI layer.
// Account 是设置页账号区展示的登录态信息，对应 /api/auth/me 的 user 字段。
type Account struct {
	Name   string `json:"name"`
	Group  string `json:"group"`
	Logged bool   `json:"logged"`
}

type Playlist struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	Privacy      int    `json:"privacy"`
	WorksCount   int    `json:"worksCount"`
	MainCoverURL string `json:"mainCoverUrl"`
	UpdatedAt    string `json:"updatedAt"`
	IsSystem     bool   `json:"isSystem"`
}

func PlaylistFromAPI(p api.Playlist) Playlist {
	return Playlist{
		ID:           p.ID,
		Name:         p.Name,
		Description:  p.Description,
		Privacy:      p.Privacy,
		WorksCount:   p.WorksCount,
		MainCoverURL: p.MainCoverURL,
		UpdatedAt:    p.UpdatedAt,
		IsSystem:     p.IsSystem(),
	}
}

// FavoriteStatus reports whether a work is marked and which playlist backs it.
type FavoriteStatus struct {
	Favorite   bool   `json:"favorite"`
	PlaylistID string `json:"playlistId"`
}
