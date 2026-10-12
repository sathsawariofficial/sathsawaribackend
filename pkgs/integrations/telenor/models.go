package telenor

type corpSMSResponse struct {
	Command  string `xml:"command"`
	Data     string `xml:"data"`
	Response string `xml:"response"`
}
