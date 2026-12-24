// Package words holds every text that is shown before the system can write by itself. The splash and
// the boot menu show them as pictures, because neither fonts nor languages are there yet.
package words

// Langs are the languages the texts exist in. English is used when nothing is known.
var Langs = []string{"en", "tr"}

// Look says how a text is set.
type Look int

const (
	State  Look = iota // what is going on, under the ring
	Note               // a quieter second line
	Label              // the name of the field
	Hint               // under the field
	Failed             // under the field, something went wrong
	Notice             // under the field, something to know
)

// Text is one line in each language.
type Text struct {
	Key    string
	Look   Look
	En, Tr string
}

// In returns the text in a language.
func (t Text) In(lang string) string {
	if lang == "tr" {
		return t.Tr
	}
	return t.En
}

// Splash lists the texts of the boot screen.
var Splash = []Text{
	{"starting", State, "Starting", "Açılıyor"},
	{"stopping", State, "Shutting down", "Kapatılıyor"},
	{"restarting", State, "Restarting", "Yeniden başlatılıyor"},
	{"preparing", State, "Getting your computer ready", "Bilgisayarın hazırlanıyor"},
	{"preparing-note", Note, "This happens only once", "Bu yalnızca bir kez olur"},
	{"updating", State, "Updating the system", "Sistem güncelleniyor"},
	{"updating-note", Note, "Leave the computer on until this is done", "Bitene kadar bilgisayarı kapatma"},
	{"firmware", State, "Updating the firmware", "Aygıt yazılımı güncelleniyor"},
	{"resetting", State, "Returning to factory settings", "Fabrika ayarlarına dönülüyor"},
	{"failed", State, "Something went wrong", "Bir sorun çıktı"},
	{"battery", State, "The battery is almost empty", "Pil bitmek üzere"},
	{"battery-note", Note, "Connect the charger, or the computer goes off in 10 seconds", "Şarj aletini tak, yoksa bilgisayar 10 saniye içinde kapanır"},
	{"touch-key", State, "Touch your security key", "Güvenlik anahtarına dokun"},

	{"password", Label, "Disk password", "Disk parolası"},
	{"password-or-key", Label, "Disk password or recovery key", "Disk parolası ya da kurtarma anahtarı"},
	{"recovery-key", Label, "Recovery key", "Kurtarma anahtarı"},
	{"pin", Label, "Disk PIN", "Disk PIN’i"},
	{"key-pin", Label, "PIN of your security key", "Güvenlik anahtarının PIN’i"},
	{"answer", Label, "Password", "Parola"},

	{"enter", Hint, "Press Enter when you have typed it", "Yazınca Enter’a bas"},
	{"opening", Hint, "Unlocking", "Açılıyor"},
	{"wrong", Failed, "That is not right, try again", "Bu doğru değil, yeniden dene"},
	{"caps", Notice, "Caps Lock is on", "Caps Lock açık"},
}

// Menu lists the texts around the entries of the boot menu.
var Menu = []Text{
	{"choose", State, "What should start?", "Hangisi açılsın?"},
	{"failed", State, "The last start did not finish", "Son açılış yarım kaldı"},
	{"failed-note", Note, "If it happens again, choose the previous version below", "Yine olursa aşağıdan önceki sürümü seç"},
	{"keys", Note, "Choose with the arrow keys, press Enter", "Ok tuşlarıyla seç, Enter’a bas"},
}

// Medium lists the entries in the menu of the installation medium. The key is the class of the entry.
var Medium = []Text{
	{"install", State, "Install Hale", "Hale’yi kur"},
	{"safe", State, "Install in safe mode", "Güvenli kipte kur"},
	{"firmware", State, "Firmware settings", "Bilgisayarın ayarları"},
}

// Keyboards names the layouts people are likely to type a disk password with, each in its own
// language. The keys are the names of the desktop; hale-splash turns those of the old console into them.
var Keyboards = []struct{ Key, Name string }{
	{"tr", "Türkçe Q"}, {"tr-f", "Türkçe F"}, {"us", "English (US)"}, {"gb", "English (UK)"},
	{"az", "Azərbaycanca"}, {"br", "Português (Brasil)"}, {"ch", "Deutsch (Schweiz)"}, {"ch-fr", "Français (Suisse)"},
	{"cz", "Čeština"}, {"de", "Deutsch"}, {"dk", "Dansk"}, {"es", "Español"}, {"fi", "Suomi"}, {"fr", "Français"},
	{"hr", "Hrvatski"}, {"hu", "Magyar"}, {"it", "Italiano"}, {"latam", "Español (América)"}, {"nl", "Nederlands"},
	{"no", "Norsk"}, {"pl", "Polski"}, {"pt", "Português"}, {"ro", "Română"}, {"rs-latin", "Srpski"},
	{"se", "Svenska"}, {"si", "Slovenščina"}, {"sk", "Slovenčina"},
}
