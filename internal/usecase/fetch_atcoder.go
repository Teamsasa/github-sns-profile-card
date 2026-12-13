package usecase

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"profile/internal/model"
)

const atCoderURL = "https://atcoder.jp"

var atCoderClient = &http.Client{Timeout: 5 * time.Second}

type atCoderHistoryEntry struct {
	ContestScreenName string
	IsRated           bool
	NewRating         *int
	EndTime           time.Time
}

// AtCoderのユーザーデータを取得する関数
func FetchAtCoderData(username string) (*model.PlatformUserInfo, error) {
	return fetchAtCoderData(atCoderClient, username)
}

func fetchAtCoderData(client *http.Client, username string) (*model.PlatformUserInfo, error) {
	historyURL := atCoderURL + "/users/" + url.PathEscape(username) + "/history/json?contestType=algo"
	user, latestContest, err := fetchAtCoderRating(client, historyURL)
	if err != nil {
		return nil, err
	}

	if contestID := strings.TrimSuffix(latestContest, ".contest.atcoder.jp"); contestID != "" {
		user.Ranking = fetchAtCoderRank(client, contestID, username)
	}
	return user, nil
}

func fetchAtCoderRating(client *http.Client, historyURL string) (*model.PlatformUserInfo, string, error) {
	resp, err := client.Get(historyURL)
	if err != nil {
		return nil, "", fmt.Errorf("fetch AtCoder rating history: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("fetch AtCoder rating history: HTTP %d", resp.StatusCode)
	}

	var history []atCoderHistoryEntry
	if err := json.NewDecoder(resp.Body).Decode(&history); err != nil {
		return nil, "", fmt.Errorf("decode AtCoder rating history: %w", err)
	}

	var latestRated atCoderHistoryEntry
	user := &model.PlatformUserInfo{}
	for _, result := range history {
		if !result.IsRated {
			continue
		}
		if result.NewRating == nil || result.EndTime.IsZero() {
			return nil, "", fmt.Errorf("AtCoder rating history contains an incomplete rated result")
		}
		user.RatedMatches++
		if !result.EndTime.Before(latestRated.EndTime) {
			latestRated = result
		}
	}
	if user.RatedMatches == 0 {
		return nil, "", fmt.Errorf("AtCoder rating history has no rated contests")
	}
	user.Rating = *latestRated.NewRating
	return user, latestRated.ContestScreenName, nil
}

// Contest results include a participant's AtCoderRank alongside their contest Place.
// AtCoderRank is optional for the card because inactive users have no public rank.
func fetchAtCoderRank(client *http.Client, contestID, username string) int {
	resultsURL := atCoderURL + "/contests/" + url.PathEscape(contestID) + "/results/json"
	resp, err := client.Get(resultsURL)
	if err != nil {
		return 0
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0
	}

	decoder := json.NewDecoder(resp.Body)
	token, err := decoder.Token()
	if err != nil || token != json.Delim('[') {
		return 0
	}
	for decoder.More() {
		var result struct {
			UserScreenName string
			AtCoderRank    int
		}
		if err := decoder.Decode(&result); err != nil {
			return 0
		}
		if strings.EqualFold(result.UserScreenName, username) {
			return max(0, result.AtCoderRank)
		}
	}
	return 0
}
