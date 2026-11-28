// Copyright (C) 2023-2026 Òscar Casajuana Alonso

package grabber

import "testing"

func TestJoinSplitVietnamese(t *testing.T) {
	for in, want := range map[string]string{
		// truyendich.fit's chapter 800, as its own reader shows it
		"Ch ư ơ ng 800 th ủ đ ộ ng l ã o gi ả n ă m th á ng":                                                                                                 "Chương 800 thủ động lão giả năm tháng",
		"Á m h ứ ng kh ở i th ế l ự c, tr ả i r ộ ng to à n b ộ thi đ ấ u đ ặ c tinh.":                                                                       "Ám hứng khởi thế lực, trải rộng toàn bộ thi đấu đặc tinh.",
		"B ị v â y b ê n ngo à i th ư ợ ng L ạ c th ê m đ ề u c ó th ể đ em ch í nh m ì nh":                                                                  "Bị vây bên ngoài thượng Lạc thêm đều có thể đem chính mình",
		"ch ỗ t ố i nhan thu th ủ y t í nh k ế":                                                                                                              "chỗ tối nhan thu thủy tính kế",
		"Cho d ù l à cao giai v ị di ệ n, mu ố n t ă ng l ê n th ự c l ự c":                                                                                  "Cho dù là cao giai vị diện, muốn tăng lên thực lực",
		"U h ồ n phao n à y ngo ạ n ý tuy ệ t đ ạ i đ a s ố ng ư ờ i l à kh ô ng c ả m m ạ o":                                                                "U hồn phao này ngoạn ý tuyệt đại đa số người là không cảm mạo",
		"thu ộ c h ạ ng ư ờ i, nhi ệ m v ụ t ừ t ừ, to à n ở v õ đ ạ o, ngo ạ n ý, ri ê ng an b à i, r ấ t í t ng ư ờ i, gi ữ g ì n, ch í nh m ì nh á i m ộ": "thuộc hạ người, nhiệm vụ từ từ, toàn ở võ đạo, ngoạn ý, riêng an bài, rất ít người, giữ gìn, chính mình ái mộ",
		"\"Đ ú ng v ậ y!\" h ắ n n ó i.":                                                                                                                     "\"Đúng vậy!\" hắn nói.",
		// text that isn't broken stays as it is
		"Áo rừng thớt tư chúng thần đứng tại nghị sự trong phòng, trong lúc nhất thời ai cũng không nói.": "Áo rừng thớt tư chúng thần đứng tại nghị sự trong phòng, trong lúc nhất thời ai cũng không nói.",
		"Lâm Đông đi a, hắn đi ở bên kia.":                     "Lâm Đông đi a, hắn đi ở bên kia.",
		"[Hiệu quả: Mỗi giây ngươi nhận được 1 điểm kỹ năng.]": "[Hiệu quả: Mỗi giây ngươi nhận được 1 điểm kỹ năng.]",
	} {
		if got := JoinSplitVietnamese(in); got != want {
			t.Errorf("JoinSplitVietnamese(%q)\n got %q\nwant %q", in, got, want)
		}
	}
}

func TestVNSyllable(t *testing.T) {
	for s, want := range map[string]bool{"người": true, "nghiêng": true, "chốt": true, "chỗt": false, "gì": true, "quyển": true, "thủđ": false, "đặc": true, "đặng": true, "xyz": false, "rấ": false, "biệ": false, "thuộch": false, "gìn": true, "ngoạn": true, "anh": true, "ếch": true, "kênh": true} {
		if got, _, _ := vnSyllable(s); got != want {
			t.Errorf("vnSyllable(%q) = %v", s, got)
		}
	}
}
