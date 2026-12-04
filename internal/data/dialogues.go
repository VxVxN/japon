package data

// Dialogue speakers. Lines stay in the phrase catalog; a dialogue only
// arranges those phrases into a short exchange.
const (
	SpeakerA = "А"
	SpeakerB = "Б"
)

// DialogueLine is one turn: who speaks, and which catalog phrase they say.
type DialogueLine struct {
	Speaker string
	Text    string
}

// Dialogue is a short scene built entirely from phrases the learner already
// studies. Text of every line is a key of AllPhrases.
type Dialogue struct {
	Title string
	Lines []DialogueLine
}

// Dialogues returns the phrase-section scenes in display order.
func Dialogues() []Dialogue {
	return []Dialogue{
		{
			Title: "Знакомство",
			Lines: []DialogueLine{
				line(SpeakerA, "こんにちは。"),
				line(SpeakerB, "こんにちは。"),
				line(SpeakerA, "はじめまして。"),
				line(SpeakerB, "はじめまして。"),
				line(SpeakerA, "ありがとう。"),
				line(SpeakerB, "いいえ。"),
				line(SpeakerA, "さようなら。"),
				line(SpeakerB, "またあした。"),
			},
		},
		{
			Title: "Утро",
			Lines: []DialogueLine{
				line(SpeakerA, "おはよう。"),
				line(SpeakerB, "おはよう。"),
				line(SpeakerA, "コーヒー、ください。"),
				line(SpeakerB, "ぎゅうにゅう、ください。"),
				line(SpeakerA, "パンはおいしいです。"),
				line(SpeakerB, "たまご、ください。"),
				line(SpeakerA, "いただきます。"),
				line(SpeakerB, "ごちそうさま。"),
			},
		},
		{
			Title: "В кафе",
			Lines: []DialogueLine{
				line(SpeakerA, "すみません。"),
				line(SpeakerB, "こんにちは。"),
				line(SpeakerA, "おちゃとごはん、ください。"),
				line(SpeakerB, "おちゃはあついです。"),
				line(SpeakerA, "みずとラーメン、ください。"),
				line(SpeakerB, "ラーメンはからいです。"),
				line(SpeakerA, "すしはおいしいです。"),
				line(SpeakerB, "うどんはおいしいです。"),
				line(SpeakerA, "ピザはおいしいです。"),
				line(SpeakerB, "いただきます。"),
				line(SpeakerA, "ごちそうさま。"),
				line(SpeakerB, "ありがとう。"),
			},
		},
		{
			Title: "В магазине",
			Lines: []DialogueLine{
				line(SpeakerA, "すみません。"),
				line(SpeakerB, "にく、ください。"),
				line(SpeakerA, "さかなはおいしいですか。"),
				line(SpeakerB, "やさいはおいしいですか。"),
				line(SpeakerA, "サラダはおいしいですか。"),
				line(SpeakerB, "はい、ケーキはおいしいです。"),
				line(SpeakerA, "バナナはやすいです。"),
				line(SpeakerB, "ケーキはやすいです。"),
				line(SpeakerA, "ケーキはあまいです。"),
				line(SpeakerB, "みかんはおいしいです。"),
				line(SpeakerA, "りんごはどこですか。"),
				line(SpeakerB, "ありがとう。"),
			},
		},
		{
			Title: "Где это?",
			Lines: []DialogueLine{
				line(SpeakerA, "すみません。"),
				line(SpeakerB, "みせはどこですか。"),
				line(SpeakerA, "こうえんはどこですか。"),
				line(SpeakerB, "えきはどこですか。"),
				line(SpeakerA, "でんしゃはおおきいです。"),
				line(SpeakerB, "ありがとう。"),
			},
		},
		{
			Title: "Дома",
			Lines: []DialogueLine{
				line(SpeakerA, "いってきます。"),
				line(SpeakerB, "またあした。"),
				line(SpeakerA, "ただいま。"),
				line(SpeakerB, "おかえり。"),
				line(SpeakerA, "こんばんは。"),
				line(SpeakerB, "おやすみ。"),
				line(SpeakerA, "おやすみ。"),
				line(SpeakerB, "さようなら。"),
			},
		},
		{
			Title: "Одежда",
			Lines: []DialogueLine{
				line(SpeakerA, "コートはどこですか。"),
				line(SpeakerB, "くろいコート。"),
				line(SpeakerA, "コートはたかいです。"),
				line(SpeakerB, "ぼうしはどこですか。"),
				line(SpeakerA, "きいろいぼうし。"),
				line(SpeakerB, "スカートはどこですか。"),
				line(SpeakerA, "しろいくつ。"),
				line(SpeakerB, "あおいくつ。"),
				line(SpeakerA, "あかいかばん。"),
				line(SpeakerB, "めがねはどこですか。"),
				line(SpeakerA, "シャツはおおきいです。"),
				line(SpeakerB, "ズボンはおおきいです。"),
				line(SpeakerA, "しろいくつした。"),
				line(SpeakerB, "ありがとう。"),
			},
		},
		{
			Title: "Семья",
			Lines: []DialogueLine{
				line(SpeakerA, "おかあさんはどこですか。"),
				line(SpeakerB, "おとうさんはどこですか。"),
				line(SpeakerA, "こどもはちいさいです。"),
				line(SpeakerB, "ともだちはどこですか。"),
				line(SpeakerA, "いえはおおきいですか。"),
				line(SpeakerB, "ねこはかわいいです。"),
				line(SpeakerA, "ねこはちいさいです。"),
				line(SpeakerB, "いぬはどこですか。"),
			},
		},
		{
			Title: "В школе",
			Lines: []DialogueLine{
				line(SpeakerA, "せんせいはどこですか。"),
				line(SpeakerB, "がっこうはおおきいです。"),
				line(SpeakerA, "ほん、ください。"),
				line(SpeakerB, "ふるいほん。"),
				line(SpeakerA, "えんぴつ、ください。"),
				line(SpeakerB, "ありがとう。"),
			},
		},
		{
			Title: "Япония",
			Lines: []DialogueLine{
				line(SpeakerA, "にほんはちいさいですか。"),
				line(SpeakerB, "アメリカはおおきいです。"),
				line(SpeakerA, "くるまはおおきいです。"),
				line(SpeakerB, "あたらしいくるま。"),
				line(SpeakerA, "みずはさむいです。"),
				line(SpeakerB, "おちゃはあついです。"),
			},
		},
	}
}

func line(speaker, text string) DialogueLine {
	return DialogueLine{Speaker: speaker, Text: text}
}
