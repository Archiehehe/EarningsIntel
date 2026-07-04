package main

import (
	"context"
	"database/sql"
	"log"
	"strings"
	"time"

	"insider-earnings-tracker/internal/marketdata"
	"insider-earnings-tracker/internal/tickerclass"
	"insider-earnings-tracker/internal/tickeridentity"
)

func ResolveTickerIdentity(ctx context.Context, db *sql.DB, clients earningsClients, ticker string) (tickeridentity.Resolution, error) {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))
	repo := tickeridentity.NewRepository(db)

	profile, found, err := repo.GetProfile(ctx, ticker)
	if err != nil {
		return tickeridentity.Resolution{}, err
	}

	aliases, err := repo.ListAliases(ctx, ticker)
	if err != nil {
		return tickeridentity.Resolution{}, err
	}
	for _, alias := range ensureBaseAliases(ticker, nil) {
		if err := repo.UpsertAlias(ctx, alias); err != nil {
			log.Printf("ticker base alias save failed ticker=%s provider=%s symbol=%s error=%s", ticker, alias.ProviderName, alias.ProviderSymbol, sanitizeLogError(err))
		}
	}
	aliases = ensureBaseAliases(ticker, aliases)

	if found && len(aliases) > 0 && !profileIsStale(profile, 7*24*time.Hour) && strings.TrimSpace(profile.WebsiteURL) != "" {
		resolution := tickeridentity.Resolution{
			Profile:    profile,
			Aliases:    aliases,
			Candidates: buildCandidateMap(ticker, profile, aliases),
		}
		logResolvedIdentity(resolution)
		return resolution, nil
	}

	profiles := []marketdata.TickerProfile{}
	aliases = ensureBaseAliases(ticker, aliases)

	recordProviderResult := func(provider string, providerProfile marketdata.TickerProfile, providerAliases []marketdata.TickerAlias, providerErr error) {
		if providerErr != nil {
			log.Printf("ticker identity provider failed provider=%s ticker=%s error=%s", provider, ticker, sanitizeLogError(providerErr))
			return
		}

		if strings.TrimSpace(providerProfile.Symbol) != "" {
			profiles = append(profiles, providerProfile)
		}

		for _, providerAlias := range providerAliases {
			alias := tickeridentity.Alias{
				InputTicker:    ticker,
				ProviderName:   providerAlias.ProviderName,
				ProviderSymbol: providerAlias.Symbol,
				CompanyName:    providerAlias.CompanyName,
				AliasType:      providerAlias.AliasType,
			}
			if err := repo.UpsertAlias(ctx, alias); err != nil {
				log.Printf("ticker alias save failed ticker=%s provider=%s symbol=%s error=%s", ticker, alias.ProviderName, alias.ProviderSymbol, sanitizeLogError(err))
				continue
			}
			aliases = append(aliases, alias)
		}
	}

	secProfile, secAliases, secErr := marketdata.FetchSECProfile(ctx, ticker)
	recordProviderResult("sec", secProfile, secAliases, secErr)

	if clients.fmpPriceTarget != nil {
		fmpProfile, fmpAliases, fmpErr := clients.fmpPriceTarget.FetchProfile(ctx, ticker)
		recordProviderResult("fmp", fmpProfile, fmpAliases, fmpErr)

		searchAliases, searchErr := clients.fmpPriceTarget.SearchSymbols(ctx, ticker)
		recordProviderResult("fmp_search", marketdata.TickerProfile{}, searchAliases, searchErr)
	}

	if clients.finnhubPriceTarget != nil {
		finnhubProfile, finnhubAliases, finnhubErr := clients.finnhubPriceTarget.FetchProfile(ctx, ticker)
		recordProviderResult("finnhub", finnhubProfile, finnhubAliases, finnhubErr)

		searchAliases, searchErr := clients.finnhubPriceTarget.SearchSymbols(ctx, ticker)
		recordProviderResult("finnhub_search", marketdata.TickerProfile{}, searchAliases, searchErr)
	}

	nasdaqProfile, nasdaqAliases, nasdaqErr := marketdata.FetchNasdaqProfile(ctx, ticker)
	recordProviderResult("nasdaq", nasdaqProfile, nasdaqAliases, nasdaqErr)

	if len(profiles) > 0 {
		profile = mergeProfiles(ticker, profiles)
		if err := repo.UpsertProfile(ctx, profile); err != nil {
			return tickeridentity.Resolution{}, err
		}
		log.Printf(
			"resolved ticker profile ticker=%s company=%q website=%q exchange=%q country=%q currency=%q type=%q foreign=%t adr=%t provider=%s provider_symbol=%s",
			profile.InputTicker,
			profile.CompanyName,
			profile.WebsiteURL,
			profile.Exchange,
			profile.Country,
			profile.Currency,
			profile.SecurityType,
			profile.IsForeignIssuer,
			profile.IsADR,
			profile.ProviderName,
			profile.ProviderSymbol,
		)
	} else if profile.InputTicker == "" {
		profile = tickeridentity.Profile{InputTicker: ticker, ProviderSymbol: ticker}
	}

	aliases, err = repo.ListAliases(ctx, ticker)
	if err != nil {
		return tickeridentity.Resolution{}, err
	}
	aliases = ensureBaseAliases(ticker, aliases)

	resolution := tickeridentity.Resolution{
		Profile:    profile,
		Aliases:    aliases,
		Candidates: buildCandidateMap(ticker, profile, aliases),
	}
	logResolvedIdentity(resolution)

	return resolution, nil
}

func fallbackResolution(ticker string) tickeridentity.Resolution {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))
	profile := tickeridentity.Profile{InputTicker: ticker, ProviderSymbol: ticker}
	aliases := ensureBaseAliases(ticker, nil)

	return tickeridentity.Resolution{
		Profile:    profile,
		Aliases:    aliases,
		Candidates: buildCandidateMap(ticker, profile, aliases),
	}
}

func ensureBaseAliases(ticker string, aliases []tickeridentity.Alias) []tickeridentity.Alias {
	providers := []string{"sentisense", "fmp", "finnhub", "nasdaq", "twelvedata", "stooq", "securitiesdb"}
	for _, provider := range providers {
		aliases = append(aliases, tickeridentity.Alias{
			InputTicker:    ticker,
			ProviderName:   provider,
			ProviderSymbol: ticker,
			AliasType:      "input",
		})
	}

	return aliases
}

func isCleanUSTicker(ticker string) bool {
	t := strings.ToUpper(strings.TrimSpace(ticker))
	if t == "" {
		return false
	}
	if tickerclass.IsKnownETF(t) {
		return false
	}
	if strings.ContainsAny(t, ".-/_") {
		return false
	}
	if len(t) < 1 || len(t) > 5 {
		return false
	}
	for _, ch := range t {
		if ch < 'A' || ch > 'Z' {
			return false
		}
	}
	return true
}

func buildCandidateMap(ticker string, profile tickeridentity.Profile, aliases []tickeridentity.Alias) map[string][]string {
	candidates := map[string][]string{}
	common := uniqueSymbols([]string{ticker, strings.ToUpper(ticker)})
	cleanUS := isCleanUSTicker(ticker)

	for _, alias := range aliases {
		provider := strings.ToLower(strings.TrimSpace(alias.ProviderName))
		symbol := strings.TrimSpace(alias.ProviderSymbol)
		if provider == "" || symbol == "" {
			continue
		}
		if !aliasMatchesProfile(ticker, profile, alias) {
			continue
		}
		if cleanUS && strings.ToUpper(symbol) != strings.ToUpper(ticker) {
			continue
		}
		candidates[provider] = uniqueSymbols(append(candidates[provider], symbol))
		if provider != "sec" && provider != "securitiesdb" {
			common = uniqueSymbols(append(common, symbol))
		}
	}

	for _, provider := range []string{"sentisense", "fmp", "finnhub", "nasdaq", "twelvedata", "stooq", "securitiesdb"} {
		if provider == "securitiesdb" {
			candidates[provider] = uniqueSymbols(append([]string{ticker}, candidates[provider]...))
			continue
		}
		candidates[provider] = uniqueSymbols(append(candidates[provider], common...))
	}

	return candidates
}

func aliasMatchesProfile(ticker string, profile tickeridentity.Profile, alias tickeridentity.Alias) bool {
	aliasType := strings.ToLower(strings.TrimSpace(alias.AliasType))
	symbol := strings.ToUpper(strings.TrimSpace(alias.ProviderSymbol))
	if symbol == "" {
		return false
	}
	if aliasType != "search" {
		return true
	}
	if symbolMatchesTicker(ticker, symbol) {
		return true
	}

	return companyNamesOverlap(profile.CompanyName, alias.CompanyName)
}

func symbolMatchesTicker(ticker string, symbol string) bool {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))
	symbol = strings.ToUpper(strings.TrimSpace(symbol))
	if ticker == "" || symbol == "" {
		return false
	}
	if symbol == ticker {
		return true
	}
	return strings.HasPrefix(symbol, ticker+".") || strings.HasPrefix(symbol, ticker+"-") || strings.HasPrefix(symbol, ticker+"_")
}

func companyNamesOverlap(profileName string, aliasName string) bool {
	profileTokens := companyTokens(profileName)
	aliasTokens := companyTokens(aliasName)
	if len(profileTokens) == 0 || len(aliasTokens) == 0 {
		return false
	}

	matches := 0
	for token := range profileTokens {
		if aliasTokens[token] {
			matches++
		}
	}

	return matches >= 2
}

func companyTokens(value string) map[string]bool {
	normalized := strings.ToLower(value)
	replacer := strings.NewReplacer(",", " ", ".", " ", "-", " ", "_", " ", "&", " ")
	normalized = replacer.Replace(normalized)

	stopWords := map[string]bool{
		"inc": true, "corp": true, "corporation": true, "co": true, "company": true,
		"ltd": true, "limited": true, "plc": true, "nv": true, "sa": true,
		"holding": true, "holdings": true, "group": true, "the": true,
	}

	tokens := map[string]bool{}
	for _, token := range strings.Fields(normalized) {
		token = strings.TrimSpace(token)
		if len(token) < 3 || stopWords[token] {
			continue
		}
		tokens[token] = true
	}

	return tokens
}

func candidateSymbols(resolution tickeridentity.Resolution, provider string, ticker string) []string {
	provider = strings.ToLower(strings.TrimSpace(provider))
	candidates := resolution.Candidates[provider]
	if len(candidates) == 0 {
		candidates = []string{strings.ToUpper(strings.TrimSpace(ticker))}
	}

	candidates = uniqueSymbols(candidates)
	candidates = filterSuffixCandidates(ticker, resolution.Profile, candidates)

	return candidates
}

func filterSuffixCandidates(ticker string, profile tickeridentity.Profile, candidates []string) []string {
	ticker = strings.ToUpper(strings.TrimSpace(ticker))
	if ticker == "" || len(candidates) <= 1 {
		return candidates
	}

	classType := tickerclass.Classify(ticker)
	if classType != tickerclass.OperatingCompany {
		return candidates
	}

	if isCleanUSTicker(ticker) {
		return candidates
	}

	if profile.IsForeignIssuer || profile.IsADR {
		return candidates
	}

	filtered := make([]string, 0, len(candidates))
	for _, c := range candidates {
		c = strings.TrimSpace(c)
		if strings.Contains(c, ".") || strings.Contains(c, "-") || strings.Contains(c, "_") {
			continue
		}
		filtered = append(filtered, c)
	}

	if len(filtered) == 0 {
		return []string{ticker}
	}

	if len(filtered) < len(candidates) {
		log.Printf("filtered %d suffix candidates for %s (%d kept)", len(candidates)-len(filtered), ticker, len(filtered))
	}

	return filtered
}

func uniqueSymbols(symbols []string) []string {
	seen := map[string]bool{}
	result := []string{}
	for _, symbol := range symbols {
		symbol = strings.TrimSpace(symbol)
		if symbol == "" {
			continue
		}
		key := strings.ToUpper(symbol)
		if seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, symbol)
	}

	return result
}

func profileIsStale(profile tickeridentity.Profile, maxAge time.Duration) bool {
	updatedAt, ok := parseSQLiteTimestamp(profile.UpdatedAt)
	if !ok {
		return true
	}

	return time.Since(updatedAt) > maxAge
}

func mergeProfiles(ticker string, profiles []marketdata.TickerProfile) tickeridentity.Profile {
	merged := tickeridentity.Profile{InputTicker: ticker}
	for _, profile := range profiles {
		if merged.CompanyName == "" {
			merged.CompanyName = strings.TrimSpace(profile.CompanyName)
		}
		if merged.WebsiteURL == "" {
			merged.WebsiteURL = strings.TrimSpace(profile.WebsiteURL)
		}
		if merged.Exchange == "" {
			merged.Exchange = strings.TrimSpace(profile.Exchange)
		}
		if merged.Country == "" {
			merged.Country = strings.TrimSpace(profile.Country)
		}
		if merged.Currency == "" {
			merged.Currency = strings.TrimSpace(profile.Currency)
		}
		if merged.SecurityType == "" {
			merged.SecurityType = strings.TrimSpace(profile.SecurityType)
		}
		if merged.ProviderName == "" && strings.TrimSpace(profile.ProviderName) != "" {
			merged.ProviderName = strings.TrimSpace(profile.ProviderName)
			merged.ProviderSymbol = strings.TrimSpace(profile.Symbol)
		}
		merged.IsForeignIssuer = merged.IsForeignIssuer || profile.IsForeignIssuer
		merged.IsADR = merged.IsADR || profile.IsADR
	}

	if merged.ProviderSymbol == "" {
		merged.ProviderSymbol = ticker
	}

	return merged
}

func logResolvedIdentity(resolution tickeridentity.Resolution) {
	counts := []string{}
	for provider, candidates := range resolution.Candidates {
		counts = append(counts, provider+"="+strings.Join(candidates, ","))
	}

	log.Printf(
		"ticker aliases generated ticker=%s foreign=%t adr=%t candidates=%s",
		resolution.Profile.InputTicker,
		resolution.Profile.IsForeignIssuer,
		resolution.Profile.IsADR,
		strings.Join(counts, " "),
	)
}
