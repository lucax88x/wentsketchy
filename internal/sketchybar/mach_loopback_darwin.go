//go:build darwin && cgo

package sketchybar

/*
#include <mach/mach.h>
#include <mach/message.h>
#include <stdlib.h>
#include <string.h>

typedef struct {
	mach_msg_header_t header;
	mach_msg_size_t descriptor_count;
	mach_msg_ool_descriptor_t descriptor;
} ws_loop_message;

typedef struct {
	ws_loop_message message;
	mach_msg_trailer_t trailer;
} ws_loop_buffer;

static kern_return_t ws_loop_open(mach_port_t *port) {
	mach_port_name_t task = mach_task_self();
	kern_return_t result = mach_port_allocate(task, MACH_PORT_RIGHT_RECEIVE, port);
	if (result != KERN_SUCCESS) return result;
	return mach_port_insert_right(task, *port, *port, MACH_MSG_TYPE_MAKE_SEND);
}

static void ws_loop_close(mach_port_t port) {
	mach_port_name_t task = mach_task_self();
	mach_port_mod_refs(task, port, MACH_PORT_RIGHT_RECEIVE, -1);
	mach_port_deallocate(task, port);
}

// ws_loop_serve receives one request and, when respond is set, answers it the
// way SketchyBar's handle_message_mach does: one out-of-line NUL-terminated text.
static mach_msg_return_t ws_loop_serve(mach_port_t port, uint32_t timeout_ms, char **request, size_t *length,
                                       int respond, char *response, uint32_t response_length) {
	ws_loop_buffer buffer = {0};
	*request = NULL;
	*length = 0;
	mach_msg_return_t result = mach_msg(&buffer.message.header, MACH_RCV_MSG | MACH_RCV_TIMEOUT, 0,
	                                    sizeof(ws_loop_buffer), port, timeout_ms, MACH_PORT_NULL);
	if (result != MACH_MSG_SUCCESS) return result;
	if (buffer.message.descriptor_count > 0 && buffer.message.descriptor.address) {
		*length = buffer.message.descriptor.size;
		*request = malloc(*length);
		if (*request) memcpy(*request, buffer.message.descriptor.address, *length);
	}
	if (respond && buffer.message.header.msgh_remote_port) {
		ws_loop_message reply = {0};
		reply.header.msgh_remote_port = buffer.message.header.msgh_remote_port;
		reply.header.msgh_bits = MACH_MSGH_BITS_SET(MACH_MSG_TYPE_COPY_SEND, 0, 0, MACH_MSGH_BITS_COMPLEX);
		reply.header.msgh_size = sizeof(ws_loop_message);
		reply.descriptor_count = 1;
		reply.descriptor.address = response;
		reply.descriptor.size = response_length;
		reply.descriptor.copy = MACH_MSG_VIRTUAL_COPY;
		reply.descriptor.deallocate = false;
		reply.descriptor.type = MACH_MSG_OOL_DESCRIPTOR;
		result = mach_msg(&reply.header, MACH_SEND_MSG | MACH_SEND_TIMEOUT, sizeof(ws_loop_message), 0,
		                  MACH_PORT_NULL, timeout_ms, MACH_PORT_NULL);
	}
	mach_msg_destroy(&buffer.message.header);
	return result;
}
*/
import "C"

import (
	"fmt"
	"log/slog"
	"time"
	"unsafe"
)

// machLoopback is a private port in this process that answers like SketchyBar,
// so the wire format is exercised without contacting a real bar.
type machLoopback struct {
	port C.mach_port_t
}

func newMachLoopback() (*machLoopback, error) {
	var port C.mach_port_t
	if result := C.ws_loop_open(&port); result != C.KERN_SUCCESS {
		return nil, fmt.Errorf("loopback: kern_return %d", int(result))
	}
	return &machLoopback{port}, nil
}

func (loopback *machLoopback) close() {
	C.ws_loop_close(loopback.port)
}

// transport sends to the loopback port in place of the bootstrap service.
func (loopback *machLoopback) transport(logger *slog.Logger) Transport {
	return machTransport{logger: logger, service: "loopback", connect: func() (uint32, func(), error) {
		return uint32(loopback.port), func() {}, nil
	}}
}

// serve receives one request; a nil response leaves it unanswered.
func (loopback *machLoopback) serve(timeout time.Duration, response *string) ([]byte, error) {
	var text *C.char
	var length C.uint32_t
	respond := C.int(0)
	if response != nil {
		respond = 1
		text = C.CString(*response)
		defer C.free(unsafe.Pointer(text))
		length = C.uint32_t(len(*response) + 1)
	}
	var request *C.char
	var size C.size_t
	//nolint:gocritic // cgo rewrites pointer arguments into identical checks.
	result := C.ws_loop_serve(loopback.port, C.uint32_t(timeout.Milliseconds()), &request, &size, respond, text, length)
	if request != nil {
		defer C.free(unsafe.Pointer(request))
	}
	if result != C.MACH_MSG_SUCCESS {
		return nil, fmt.Errorf("loopback: mach_msg %#x", uint32(result))
	}
	return C.GoBytes(unsafe.Pointer(request), C.int(size)), nil
}
