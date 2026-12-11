package data

import (
	"maps"
	"sort"
)

// Phrase categories shown by the phrases learning flow.
var (
	FoodPhrases = map[string]string{
		"おちゃとごはん、ください。":  "Tea and rice, please.",
		"みずとラーメン、ください。":  "Water and ramen, please.",
		"ピザはおいしいです。":     "Pizza is tasty.",
		"サラダはおいしいですか。":   "Is the salad tasty?",
		"はい、ケーキはおいしいです。": "Yes, cake is tasty.",
		"パンはおいしいです。":     "Bread is tasty.",
		"にく、ください。":       "Meat, please.",
		"さかなはおいしいですか。":   "Is the fish tasty?",
		"りんごはどこですか。":     "Where is the apple?",
		"ぎゅうにゅう、ください。":   "Milk, please.",
		"すしはおいしいです。":     "Sushi is tasty.",
		"みかんはおいしいです。":    "The orange is tasty.",
		"たまご、ください。":      "An egg, please.",
		"やさいはおいしいですか。":   "Are the vegetables tasty?",
		"コーヒー、ください。":     "Coffee, please.",
		"バナナはやすいです。":     "The banana is cheap.",
		"うどんはおいしいです。":    "Udon is tasty.",
		// The pair that lets «большой и вкусный» be learned as one phrase: these
		// two sentences are the only place where おおきい and おいしい occur together,
		// so learning them frees both words for the dictionary.
		"おおきくておいしいパン。":    "Big and tasty bread.",
		"みせはおおきくておいしいです。": "The shop is big and tasty.",
	}
	CommonPhrases = map[string]string{
		"こんばんは。":  "Good evening!",
		"こんにちは。":  "Hello!",
		"おはよう。":   "Good morning!",
		"またあした。":  "See you tomorrow.",
		"はじめまして。": "Nice to meet you.",
		"さようなら。":  "Goodbye.",
		"おやすみ。":   "Good night.",
		"ありがとう。":  "Thank you.",
		"すみません。":  "Excuse me.",
		"いいえ。":    "No.",
		"いただきます。": "Let's eat.",
		"ごちそうさま。": "Thank you for the meal.",
		"いってきます。": "I'm off.",
		"ただいま。":   "I'm home.",
		"おかえり。":   "Welcome back.",
	}
	ClothesPhrases = map[string]string{
		"あかいかばん。":     "The red bag.",
		"しろいくつ。":      "The white shoes.",
		"コートはどこですか。":  "Where is the coat?",
		"あおいくつ。":      "The blue shoes.",
		"くろいコート。":     "The black coat.",
		"ぼうしはどこですか。":  "Where is the hat?",
		"シャツはおおきいです。": "The shirt is big.",
		"ズボンはおおきいです。": "The pants are big.",
		"スカートはどこですか。": "Where is the skirt?",
		"しろいくつした。":    "The white socks.",
		"きいろいぼうし。":    "The yellow hat.",
		"めがねはどこですか。":  "Where are the glasses?",
	}
	EtcPhrases = map[string]string{
		"アメリカはおおきいです。": "America is big.",
		"にほんはちいさいですか。": "Is Japan small?",
		"ねこはちいさいです。":   "The cat is small.",
		"いぬはどこですか。":    "Where is the dog?",
		"いえはおおきいですか。":  "Is the house big?",
		"くるまはおおきいです。":  "The car is big.",
		"ほん、ください。":     "A book, please.",
		"ともだちはどこですか。":  "Where is the friend?",
		"せんせいはどこですか。":  "Where is the teacher?",
		"コートはたかいです。":   "The coat is expensive.",
		"ケーキはやすいです。":   "The cake is cheap.",
		"がっこうはおおきいです。": "The school is big.",
		"えきはどこですか。":    "Where is the station?",
		"でんしゃはおおきいです。": "The train is big.",
		"えんぴつ、ください。":   "A pencil, please.",
		"こどもはちいさいです。":  "The child is small.",
		"おかあさんはどこですか。": "Where is the mother?",
		"おとうさんはどこですか。": "Where is the father?",
		"あたらしいくるま。":    "A new car.",
		"ふるいほん。":       "An old book.",
		"おちゃはあついです。":   "The tea is hot.",
		"みずはさむいです。":    "The water is cold.",
		"ケーキはあまいです。":   "The cake is sweet.",
		"ラーメンはからいです。":  "The ramen is spicy.",
		"ねこはかわいいです。":   "The cat is cute.",
		"みせはどこですか。":    "Where is the shop?",
		"こうえんはどこですか。":  "Where is the park?",
	}
)

// PhraseWithAll returns the catalog phrase that contains every one of the
// given words in its tokenization, and whether such a phrase exists. Several
// phrases may match; the first hit in sorted order is returned so the choice
// stays stable across runs.
func PhraseWithAll(words ...string) (string, bool) {
	all := AllPhrases()
	keys := make([]string, 0, len(all))
	for k := range all {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		toks := PhraseWords(k)
		ok := true
		for _, w := range words {
			found := false
			for _, t := range toks {
				if t == w {
					found = true
					break
				}
			}
			if !found {
				ok = false
				break
			}
		}
		if ok {
			return k, true
		}
	}
	return "", false
}

// AllPhrases merges every category into a single map.
func AllPhrases() map[string]string {
	all := map[string]string{}
	for _, m := range []map[string]string{FoodPhrases, CommonPhrases, ClothesPhrases, EtcPhrases} {
		maps.Copy(all, m)
	}
	return all
}
