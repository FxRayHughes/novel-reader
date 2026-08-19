package syncclient

import "testing"

// TestParseWebsiteCatalog 固定默认页的最小 HTML 契约，防止分页导航中的重复链接生成重复卡片。
func TestParseWebsiteCatalog(t *testing.T) {
	body := `<a href="/book/10461.html"><span>《第一本书》作者：甲</span></a>
		<a href="/book/10461.html"><span>《第一本书》作者：甲</span></a>
		<a href="/book/10460.html"><span>《第二本书》作者：乙</span></a>`
	books := parseWebsiteCatalog(body, "", "")
	if len(books) != 2 {
		t.Fatalf("expected two unique books, got %#v", books)
	}
	if books[0].BookKey != "zxcs:10461" || books[0].Title != "第一本书" || books[0].Author != "甲" {
		t.Fatalf("unexpected first catalog book: %#v", books[0])
	}
}

// TestParseWebsiteCatalogQuery 保证客户端在网站返回宽松匹配结果时仍执行本地关键词过滤。
func TestParseWebsiteCatalogQuery(t *testing.T) {
	body := `<a href="/book/1.html"><span>《天枢》作者：徐公子胜治</span></a>
		<a href="/book/2.html"><span>《其他书》作者：其他人</span></a>`
	books := parseWebsiteCatalog(body, "徐公子", "")
	if len(books) != 1 || books[0].BookKey != "zxcs:1" {
		t.Fatalf("unexpected filtered catalog: %#v", books)
	}
}
