package kronan

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"strings"
)

type Client struct {
	baseURL    string
	token      string
	httpClient *http.Client
}

func NewClient(baseURL, token string, httpClient *http.Client) *Client {
	return &Client{
		baseURL:    strings.TrimRight(baseURL, "/"),
		token:      token,
		httpClient: httpClient,
	}
}

func (c *Client) Enabled() bool {
	return c != nil && strings.TrimSpace(c.token) != ""
}

type Category struct {
	Slug     string           `json:"slug"`
	Name     string           `json:"name"`
	Children []CategoryLevel1 `json:"children"`
}

type CategoryLevel1 struct {
	Slug     string           `json:"slug"`
	Name     string           `json:"name"`
	Children []CategoryLevel2 `json:"children"`
}

type CategoryLevel2 struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

type CategoryProducts struct {
	Name        string        `json:"name"`
	Count       int           `json:"count"`
	Page        int           `json:"page"`
	PageCount   int           `json:"pageCount"`
	HasNextPage bool          `json:"hasNextPage"`
	Products    []ProductList `json:"products"`
}

type ProductList struct {
	SKU                string `json:"sku"`
	Name               string `json:"name"`
	Thumbnail          string `json:"thumbnail"`
	Price              int    `json:"price"`
	DiscountedPrice    int    `json:"discountedPrice"`
	DiscountPercent    int    `json:"discountPercent"`
	OnSale             bool   `json:"onSale"`
	PriceInfo          string `json:"priceInfo"`
	ChargedByWeight    bool   `json:"chargedByWeight"`
	PricePerKilo       *int   `json:"pricePerKilo"`
	BaseComparisonUnit string `json:"baseComparisonUnit"`
	TemporaryShortage  bool   `json:"temporaryShortage"`
	CategoryPath       string `json:"categoryPath"`
	Brand              string `json:"brand"`
}

type ProductDetail struct {
	ProductList
	Description     string            `json:"description"`
	Image           string            `json:"image"`
	CountryOfOrigin string            `json:"countryOfOrigin"`
	Tags            []ProductTag      `json:"tags"`
	Nutrition       map[string]string `json:"nutrition"`
}

type ProductTag struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

func (c *Client) ListCategories(ctx context.Context) ([]Category, error) {
	var categories []Category
	if err := c.doJSON(ctx, http.MethodGet, "/api/v1/categories/", nil, &categories); err != nil {
		return nil, err
	}
	return categories, nil
}

func (c *Client) CategoryProducts(ctx context.Context, slug string, pageNumber int) (CategoryProducts, error) {
	query := url.Values{}
	if pageNumber > 1 {
		query.Set("page", fmt.Sprintf("%d", pageNumber))
	}

	var page CategoryProducts
	if err := c.doJSON(ctx, http.MethodGet, "/api/v1/categories/"+url.PathEscape(slug)+"/products/", query, &page); err != nil {
		return CategoryProducts{}, err
	}
	return page, nil
}

func (c *Client) Product(ctx context.Context, sku string) (ProductDetail, error) {
	var product ProductDetail
	if err := c.doJSON(ctx, http.MethodGet, "/api/v1/products/"+url.PathEscape(sku)+"/", nil, &product); err != nil {
		return ProductDetail{}, err
	}
	return product, nil
}

func (c *Client) doJSON(ctx context.Context, method, endpoint string, query url.Values, target any) error {
	base, err := url.Parse(c.baseURL)
	if err != nil {
		return fmt.Errorf("parse base url: %w", err)
	}

	base.Path = path.Join(base.Path, endpoint)
	if strings.HasSuffix(endpoint, "/") && !strings.HasSuffix(base.Path, "/") {
		base.Path += "/"
	}
	if len(query) > 0 {
		base.RawQuery = query.Encode()
	}

	req, err := http.NewRequestWithContext(ctx, method, base.String(), nil)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("Authorization", "AccessToken "+c.token)
	req.Header.Set("Accept", "application/json")

	res, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("%s %s: %w", method, base.String(), err)
	}
	defer res.Body.Close()

	if res.StatusCode < http.StatusOK || res.StatusCode >= http.StatusMultipleChoices {
		payload, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
		return fmt.Errorf("%s %s: unexpected status %d: %s", method, base.String(), res.StatusCode, strings.TrimSpace(string(payload)))
	}

	if err := json.NewDecoder(res.Body).Decode(target); err != nil {
		return fmt.Errorf("decode response: %w", err)
	}

	return nil
}
