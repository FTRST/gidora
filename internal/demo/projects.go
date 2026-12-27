package demo

import "github.com/occupysaas/gidora/internal/metadata"

var projects = []project{
	{
		key: "BIKE", name: "Bike shop website", description: "The new website of a small bike shop.",
		lead: mei, members: []string{noam, greta, caio},
		components: []component{
			{"Booking", "Choosing a day and booking a repair.", greta},
			{"Shop", "Products, the cart and vouchers.", noam},
			{"Texts and photos", "", mei},
		},
		versions: []version{
			{"1.0", "The shop with products and a cart.", -60, -14, true},
			{"1.1", "Booking a repair online.", -13, 14, false},
			{"2.0", "", 0, 75, false},
		},
		links: []relation{{1, blocks, 3}, {5, blocks, 3}, {2, relates, 1}},
		issues: []issue{
			{
				kind: "Story", comments: []comment{
					{caio, []object{p(text("Should people be able to book for the same day?"))}},
					{greta, []object{p(text("Not at first. The workshop needs a day to order parts, so I’ll start with "), strong("tomorrow"), text(" as the earliest day."))}},
				},
				summary: "Customers can book a repair online", status: metadata.InProgress, priority: "High",
				reporter: mei, assignee: greta, due: 9, labels: []string{"booking", "website"}, components: []string{"Booking"}, fixedIn: []string{"1.1"},
				text: []object{
					p(text("Today people call us to book a repair, and "), strong("half of the calls come while the shop is closed"), text(".")),
					heading("What it needs"),
					bullets("Pick a day and a morning or afternoon.", "Describe the problem and add a phone number.", "Get a confirmation by email."),
					heading("Not now"),
					p(text("Paying in advance. We can look at that "), em("after the first summer"), text(".")),
				},
			},
			{
				kind: "Bug", comments: []comment{
					{noam, []object{p(text("Found it. The discount is added again each time the cart is opened."))}},
				},
				summary: "The total is wrong with two vouchers in the cart", priority: "Highest",
				reporter: greta, assignee: noam, due: 2, labels: []string{"cart"}, components: []string{"Shop"}, affects: []string{"1.0"}, fixedIn: []string{"1.1"},
				text: []object{
					steps("Put a helmet in the cart.", "Add the voucher SPRING, then the voucher HELMET.", "Look at the total."),
					p(text("The second voucher is taken off twice. The log shows this:")),
					codeBlock("subtotal  60.00\nSPRING    -6.00\nHELMET   -10.00\nHELMET   -10.00\ntotal     34.00"),
					p(text("Expected: "), code("44.00"), text(".")),
				},
			},
			{
				kind:     "Task",
				summary:  "Check every page of the new website on an old phone, a tablet and a wide screen, with large text and with a slow connection, and write down each place where something is cut off, overlaps, or takes longer than a few seconds to appear",
				reporter: mei, assignee: caio, due: 21, labels: []string{"website", "testing"}, fixedIn: []string{"1.1"},
			},
			{
				kind: "Task", summary: "Publish the opening hours for the holidays", priority: "High",
				reporter: noam, assignee: mei, due: -2, labels: []string{"content"}, components: []string{"Texts and photos"},
				text: []object{p(text("We close at 14:00 on the last two days of the year. "), strike("The workshop stays open."), text(" The workshop closes too."))},
			},
			{
				kind: "Task", summary: "Take new photos of the workshop", status: metadata.Finished, priority: "Low",
				reporter: mei, assignee: caio, labels: []string{"content"}, components: []string{"Texts and photos"}, fixedIn: []string{"1.0"},
				text: []object{p(text("Without people in them, so that we don't have to ask everyone for permission."))},
			},
			{kind: "Story", summary: "Show which bikes are in stock", backlog: true, priority: "Low", reporter: caio, fixedIn: []string{"2.0"}},
			{
				level: metadata.EpicLevel, summary: "Online booking", status: metadata.InProgress, priority: "High", reporter: mei, assignee: mei, labels: []string{"booking"},
				text: []object{p(text("Everything that customers need to book a repair without calling us."))}, epicOf: []int{1, 3},
			},
			{level: metadata.SubtaskLevel, parent: 1, summary: "Draw the form for choosing a day", status: metadata.Finished, reporter: greta, assignee: greta, fixedIn: []string{"1.1"}},
			{level: metadata.SubtaskLevel, parent: 1, summary: "Send the confirmation by email", reporter: greta, assignee: noam, due: 6},
		},
	},
	{
		key: "GARTEN", name: "Gemeinschaftsgarten", description: "Planung für den Garten hinter dem Bürgerhaus.",
		lead: greta, members: []string{mei, elodie},
		components: []component{{"Beete", "Alles, was wächst.", greta}, {"Wasser", "Regentonne, Leitungen und Gießplan.", mei}},
		links:      []relation{{2, relates, 1}},
		issues: []issue{
			{
				kind: "Task", summary: "Hochbeete vor dem ersten Frost abdecken", status: metadata.InProgress, priority: "High",
				reporter: greta, assignee: greta, due: 5, labels: []string{"beete", "winter"}, components: []string{"Beete", "Wasser"},
				text: []object{
					p(text("Das Vlies liegt im Schuppen, "), strong("rechts hinter der Schubkarre"), text(".")),
					bullets("Kräuter zurückschneiden", "Vlies auslegen und mit Steinen beschweren", "Wasserhahn im Hof abdrehen"),
				},
			},
			{
				kind: "Bug", comments: []comment{
					{greta, []object{p(text("Ich habe noch eine passende Dichtung im Keller und bringe sie am Samstag mit."))}},
				},
				summary: "Die Regentonne läuft am unteren Ventil aus", priority: "Highest",
				reporter: mei, assignee: greta, due: 1, labels: []string{"wasser"}, components: []string{"Wasser"},
				text: []object{
					p(text("Über Nacht war die halbe Tonne leer. Ich habe vorerst einen Eimer daruntergestellt.")),
					quote(p(text("Vermutlich ist nur die Dichtung spröde. Eine neue kostet nicht viel."))),
				},
			},
			{
				kind: "Story", summary: "Mitglieder tragen sich selbst in den Gießplan ein", backlog: true,
				reporter: elodie, labels: []string{"gießplan"},
				text: []object{
					p(text("Bisher hängt der Plan am Schuppen, und wer im Urlaub ist, kann ihn nicht sehen.")),
					heading("Offene Fragen"),
					steps("Wie viele Personen brauchen wir pro Tag?", "Wer springt ein, wenn jemand krank wird?"),
				},
			},
			{
				kind: "Task", summary: "Haftpflichtversicherungsbescheinigung für das Sommerfest anfordern", status: metadata.Finished,
				reporter: greta, assignee: mei, labels: []string{"sommerfest"},
			},
			{kind: "Task", summary: "Saatgut für das Frühjahr bestellen", backlog: true, priority: "Low", reporter: mei, assignee: elodie, due: 40},
		},
	},
	{
		key: "FETE", name: "Fête de quartier", description: "Préparation de la fête de la rue des Tilleuls.",
		lead: elodie, members: []string{greta, caio, noam},
		links: []relation{{1, blocks, 4}, {5, relates, 4}},
		issues: []issue{
			{
				kind: "Task", comments: []comment{
					{caio, []object{p(text("J’ai le plan de la rue. Il manque encore l’attestation d’assurance."))}},
					{elodie, []object{p(text("Merci, je l’ai demandée ce matin."))}},
				},
				summary: "Demander l’autorisation de fermer la rue", status: metadata.InProgress, priority: "Highest",
				reporter: elodie, assignee: elodie, due: 4, labels: []string{"mairie"},
				text: []object{
					p(text("La mairie demande le dossier complet "), strong("au moins deux mois avant la fête"), text(".")),
					bullets("Le plan de la rue", "L’attestation d’assurance", "Le nom des deux responsables"),
					p(text("Le formulaire se trouve sur "), link("le site de la mairie", "https://example.com/formulaire"), text(".")),
				},
			},
			{
				kind: "Story", summary: "Les voisins proposent un plat ou une activité", priority: "High",
				reporter: caio, assignee: elodie, due: 18, labels: []string{"repas", "bénévoles"},
				text: []object{
					p(text("L’an dernier, nous avions onze salades et un seul dessert. Une liste partagée éviterait cela.")),
					quote(p(text("Et si chaque immeuble choisissait un pays ?"))),
				},
			},
			{
				kind: "Bug", summary: "L’affiche annonce la mauvaise date", status: metadata.Finished, priority: "Highest",
				reporter: noam, assignee: caio, labels: []string{"affiche"},
				text: []object{p(text("Il est écrit "), strike("samedi 12"), text(" au lieu de "), strong("samedi 19"), text("."))},
			},
			{kind: "Task", summary: "Emprunter vingt tables et une sonorisation", reporter: elodie, assignee: greta, due: 25, labels: []string{"matériel"}},
			{kind: "Task", summary: "Prévoir une solution en cas de pluie", backlog: true, priority: "Low", reporter: greta},
		},
	},
	{
		key: "CAFE", name: "Café da Praça", description: "Abertura de um café de bairro.",
		lead: caio, members: []string{mei, elodie},
		links: []relation{{4, blocks, 1}},
		issues: []issue{
			{
				kind: "Story", summary: "Clientes fazem o pedido pelo celular", status: metadata.InProgress, priority: "High",
				reporter: caio, assignee: mei, due: 12, labels: []string{"cardápio", "pedidos"},
				text: []object{
					p(text("Cada mesa terá um código. Ao apontar a câmera, a pessoa vê o cardápio e faz o pedido "), em("sem instalar nada"), text(".")),
					heading("Pronto quando"),
					bullets("O pedido chega à cozinha com o número da mesa.", "É possível tirar um ingrediente.", "Quem preferir ainda pode pedir no balcão."),
				},
			},
			{
				kind: "Bug", comments: []comment{
					{caio, []object{p(text("O problema some quando a impressora usa UTF-8. Vou testar amanhã com um pedido de verdade."))}},
				},
				summary: "A impressora da cozinha corta os acentos", priority: "High",
				reporter: elodie, assignee: caio, due: 3, labels: []string{"cozinha"},
				text: []object{
					p(text("O pedido sai assim:")),
					codeBlock("2x P?o de queijo\n1x Caf? com a??car"),
					p(text("Deveria sair “Pão de queijo” e “Café com açúcar”.")),
				},
			},
			{kind: "Task", summary: "Escolher o fornecedor de café em grão", status: metadata.Finished, reporter: caio, assignee: caio, labels: []string{"compras"}},
			{
				kind: "Task", summary: "Definir os preços do cardápio de inverno", reporter: mei, assignee: caio, due: -1, labels: []string{"cardápio"},
				text: []object{steps("Calcular o custo de cada prato.", "Comparar com o cardápio atual.", "Combinar os preços com a equipe.")},
			},
			{kind: "Task", summary: "Plantar flores na entrada", backlog: true, priority: "Lowest", reporter: elodie},
		},
	},
	{
		key: "SIFRIA", name: "ספריית השכונה", description: "אתר חדש לספרייה קטנה בשכונה.",
		lead: noam, members: []string{mei, greta},
		links: []relation{{2, relates, 1}},
		issues: []issue{
			{
				kind: "Story", summary: "קוראים מאריכים השאלה בעצמם באתר", status: metadata.InProgress, priority: "High",
				reporter: noam, assignee: noam, due: 8, labels: []string{"השאלות", "אתר"},
				text: []object{
					p(text("קוראים רבים מתקשרים לספרייה "), strong("רק כדי להאריך השאלה"), text(". כדאי לאפשר להם לעשות זאת בעצמם.")),
					heading("כללים"),
					bullets("אפשר להאריך כל השאלה פעמיים לכל היותר.", "אי אפשר להאריך ספר שמישהו אחר הזמין.", "לאחר ההארכה מוצג תאריך ההחזרה החדש."),
				},
			},
			{
				kind: "Bug", comments: []comment{
					{noam, []object{p(text("הצלחתי לשחזר את התקלה. היא מופיעה רק כשהשם מתחיל באות גדולה."))}},
				},
				summary: "החיפוש מציג שגיאה 500 כשמקלידים שם באנגלית, למשל Alice", priority: "Highest",
				reporter: mei, assignee: noam, due: 1, labels: []string{"חיפוש", "search"},
				text: []object{
					steps("פותחים את דף החיפוש.", "מקלידים Alice ולוחצים על Enter.", "במקום תוצאות מופיעה הודעת שגיאה."),
					p(text("הכתובת שנשלחה היא "), code("/search?q=Alice&page=1"), text(".")),
				},
			},
			{
				kind: "Task", summary: "הזמנת 30 כיסאות לערב הקריאה", reporter: noam, assignee: greta, due: 14, labels: []string{"אירועים"},
				text: []object{p(text("הפרטים נמצאים "), link("בדף האירוע", "https://example.com/reading-night"), text("."))},
			},
			{kind: "Task", summary: "סידור המדפים באגף הילדים", status: metadata.Finished, reporter: greta, assignee: noam},
			{kind: "Task", summary: "בחירת שעות פתיחה לחודשי הקיץ", backlog: true, priority: "Low", reporter: noam},
		},
	},
}
