//go:build darwin

package notify

//#include <stdlib.h>
import "C"

import "github.com/ThreeDotsLabs/bento/internal/crash"

//export bentoNotificationClicked
func bentoNotificationClicked(ident *C.char) {
	defer crash.Recover("opening a clicked notification")
	clicked(C.GoString(ident))
}

//export bentoNotificationsAuthorized
func bentoNotificationsAuthorized(state C.int, why *C.char) {
	defer crash.Recover("hearing whether notifications are allowed")
	authorized(int(state), C.GoString(why))
}

//export bentoNotificationPosted
func bentoNotificationPosted(ident, err *C.char) {
	defer crash.Recover("hearing a notification was posted")
	msg := ""
	if err != nil {
		msg = C.GoString(err)
	}
	posted(C.GoString(ident), msg)
}
