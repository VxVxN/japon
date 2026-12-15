package data

// Grammar topics of the "Грамматика" section of the phrase hub: short theory
// cards about how the language is built, as opposed to the phrase catalog
// (ready-made sentences) and its dictionary (single words).
//
// The model is intentionally plain text plus a small example structure so a
// new topic is only a new entry in GrammarTopics() — no server or client code
// has to change when the section grows.

// GrammarExample is one sentence that demonstrates a rule: the Japanese text,
// its translation and a short note about the part of the sentence the topic
// is about.
type GrammarExample struct {
	Ja          string
	Translation string
	Note        string
}

// GrammarPoint is one paragraph of a topic: a heading ("Соединять прилагательные")
// and the explanation lines shown under it.
type GrammarPoint struct {
	Heading string
	Lines   []string
}

// GrammarTopic is one theory card of the grammar section.
type GrammarTopic struct {
	ID       string
	Title    string
	Subtitle string
	Summary  string
	Points   []GrammarPoint
	Examples []GrammarExample
	Tip      string
}

// GrammarTopics returns every grammar topic in display order. Only one topic
// exists for now; the list is a slice so adding the next lesson means adding
// an element here.
func GrammarTopics() []GrammarTopic {
	return []GrammarTopic{
		{
			ID:       "kute-to-de",
			Title:    "くて、と и で",
			Subtitle: "Три способа соединить части предложения",
			Summary: "В японском нет союза «и» для слов: вместо него признаки и предметы склеиваются " +
				"специальными формами и частицами. くて связывает прилагательные, と перечисляет предметы, " +
				"а で показывает способ, средство или причину действия.",
			Points: []GrammarPoint{
				{
					Heading: "１．くて — «и» между прилагательными",
					Lines: []string{
						"い-прилагательное теряет конечное い и получает くて: おおきい → おおきくて.",
						"Получается одно описание из двух признаков: 「おおきくておいしい」— «большой и вкусный».",
						"Порядок такой же, как в русском: сначала первый признак, потом второй.",
						"Отрицание другой формой: おおかくない（大きくない）«не большой», поэтому «маленький и вкусный» — 「ちいさくておいしい」.",
					},
				},
				{
					Heading: "２．と — «и» между существительными",
					Lines: []string{
						"と ставится после последнего предмета списка: AとB «A и B».",
						"Это именно союз «и»: он соединяет предметы, а не признаки.",
						"Сказуемое у такого перечисления одно на всех: 「おちゃとごはん、ください。」— «Чай и рис, пожалуйста.»",
						"Не путайте с は: は помечает тему («что мы обсуждаем»), と перечисляет («что именно»).",
					},
				},
				{
					Heading: "３．で — способ, средство, место действия",
					Lines: []string{
						"«существительное + で» отвечает на вопросы «чем? как? где происходит действие?».",
						"Средство: でんしゃで行きます «поехать на поезде».",
						"Способ: にほんごで話します «говорить по-японски».",
						"Место действия: こうえんで遊びます «гулять в парке» (は здесь нельзя: で отмечает площадку самого действия).",
						"Причина: 雨で中止 «из-за дождя отменили».",
					},
				},
				{
					Heading: "Как выбрать",
					Lines: []string{
						"Два признака одного предмета → くて.",
						"Два разных предмета → と.",
						"Действие чем-то / где-то / почему-то → で.",
					},
				},
			},
			Examples: []GrammarExample{
				{
					Ja:          "おおきくておいしいパン。",
					Translation: "Большой и вкусный хлеб.",
					Note:        "おおきい → おおきくて: два прилагательных склеены в одно описание хлеба.",
				},
				{
					Ja:          "みせはおおきくておいしいです。",
					Translation: "Магазин большой и вкусный.",
					Note:        "は помечает тему (магазин), くて связывает признаки, です вежливо завершает.",
				},
				{
					Ja:          "おちゃとごはん、ください。",
					Translation: "Чай и рис, пожалуйста.",
					Note:        "と перечисляет предметы заказа: чай И рис.",
				},
				{
					Ja:          "みずとラーメン、ください。",
					Translation: "Вода и рамен, пожалуйста.",
					Note:        "Тот же список: みずとラーメン — «вода и рамен».",
				},
				{
					Ja:          "でんしゃで いきます。",
					Translation: "Поехать на поезде.",
					Note:        "で после でんしゃ указывает средство передвижения.",
				},
				{
					Ja:          "にほんごで かけて ください。",
					Translation: "Напишите это по-японски, пожалуйста.",
					Note:        "で после にほんご обозначает способ действия — язык.",
				},
			},
			Tip: "Проверьте себя: если между словами можно поставить русское «и» и речь о признаках — " +
				"это くて, о предметах — と. Если вопрос «чем? как? где? почему?» — это で.",
		},
	}
}

// GrammarTopicByID returns the topic with the given id.
func GrammarTopicByID(id string) (GrammarTopic, bool) {
	for _, t := range GrammarTopics() {
		if t.ID == id {
			return t, true
		}
	}
	return GrammarTopic{}, false
}
