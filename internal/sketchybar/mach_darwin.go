//go:build darwin && cgo

package sketchybar

/*
#include <mach/mach.h>
#include <mach/message.h>
#include <servers/bootstrap.h>
#include <stdlib.h>
#include <string.h>

// The layout SketchyBar exchanges: one out-of-line buffer of NUL-separated tokens.
typedef struct {
	mach_msg_header_t header;
	mach_msg_size_t descriptor_count;
	mach_msg_ool_descriptor_t descriptor;
} ws_message;

typedef struct {
	ws_message message;
	mach_msg_trailer_t trailer;
} ws_buffer;

static kern_return_t ws_lookup(const char *name, mach_port_t *port) {
	mach_port_t bootstrap;
	kern_return_t result = task_get_special_port(mach_task_self(), TASK_BOOTSTRAP_PORT, &bootstrap);
	if (result != KERN_SUCCESS) return result;
	result = bootstrap_look_up(bootstrap, name, port);
	mach_port_deallocate(mach_task_self(), bootstrap);
	return result;
}

static void ws_release_send(mach_port_t port) {
	mach_port_deallocate(mach_task_self(), port);
}

static kern_return_t ws_reply_port(mach_port_t *port) {
	mach_port_name_t task = mach_task_self();
	kern_return_t result = mach_port_allocate(task, MACH_PORT_RIGHT_RECEIVE, port);
	if (result != KERN_SUCCESS) return result;
	result = mach_port_insert_right(task, *port, *port, MACH_MSG_TYPE_MAKE_SEND);
	if (result != KERN_SUCCESS) mach_port_mod_refs(task, *port, MACH_PORT_RIGHT_RECEIVE, -1);
	return result;
}

// Destroying the receive right also drops a reply that arrives later.
static void ws_release_reply(mach_port_t port) {
	mach_port_name_t task = mach_task_self();
	mach_port_mod_refs(task, port, MACH_PORT_RIGHT_RECEIVE, -1);
	mach_port_deallocate(task, port);
}

static mach_msg_return_t ws_send(mach_port_t destination, char *message, uint32_t length,
                                 mach_port_t reply, uint32_t timeout_ms) {
	ws_message msg = {0};
	msg.header.msgh_remote_port = destination;
	msg.header.msgh_local_port = reply;
	msg.header.msgh_id = reply;
	msg.header.msgh_bits = MACH_MSGH_BITS_SET(MACH_MSG_TYPE_COPY_SEND, MACH_MSG_TYPE_MAKE_SEND, 0,
	                                          MACH_MSGH_BITS_COMPLEX);
	msg.header.msgh_size = sizeof(ws_message);
	msg.descriptor_count = 1;
	msg.descriptor.address = message;
	msg.descriptor.size = length;
	msg.descriptor.copy = MACH_MSG_VIRTUAL_COPY;
	msg.descriptor.deallocate = false;
	msg.descriptor.type = MACH_MSG_OOL_DESCRIPTOR;
	return mach_msg(&msg.header, MACH_SEND_MSG | MACH_SEND_TIMEOUT, sizeof(ws_message), 0,
	                MACH_PORT_NULL, timeout_ms, MACH_PORT_NULL);
}

// ws_receive copies the reply text into malloc'd memory the caller frees.
static mach_msg_return_t ws_receive(mach_port_t port, uint32_t timeout_ms, char **out, size_t *length) {
	ws_buffer buffer = {0};
	*out = NULL;
	*length = 0;
	mach_msg_return_t result = mach_msg(&buffer.message.header, MACH_RCV_MSG | MACH_RCV_TIMEOUT, 0,
	                                    sizeof(ws_buffer), port, timeout_ms, MACH_PORT_NULL);
	if (result != MACH_MSG_SUCCESS) return result;
	if ((buffer.message.header.msgh_bits & MACH_MSGH_BITS_COMPLEX) && buffer.message.descriptor_count > 0 &&
	    buffer.message.descriptor.address) {
		const char *data = buffer.message.descriptor.address;
		size_t size = strnlen(data, buffer.message.descriptor.size);
		*out = malloc(size + 1);
		if (*out) {
			memcpy(*out, data, size);
			(*out)[size] = '\0';
			*length = size;
		}
	}
	mach_msg_destroy(&buffer.message.header);
	return MACH_MSG_SUCCESS;
}
*/
import "C"

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"
	"unsafe"
)

// sendTimeout matches SketchyBar's own client: a wedged daemon fails the send.
const sendTimeout = 5 * time.Second

// receiveSlice bounds each blocking receive so cancellation is noticed promptly.
const receiveSlice = 50 * time.Millisecond

type machTransport struct {
	logger  *slog.Logger
	service string
	// connect returns a send right to the daemon and its release.
	connect func() (uint32, func(), error)
}

// NewMachTransport talks to SketchyBar's bootstrap service directly, the way
// its CLI does, without starting a process per message.
func NewMachTransport(logger *slog.Logger, barName string) (Transport, error) {
	service := ServiceName(barName)
	return machTransport{logger: logger, service: service, connect: func() (uint32, func(), error) {
		return lookup(service)
	}}, nil
}

func lookup(service string) (uint32, func(), error) {
	name := C.CString(service)
	defer C.free(unsafe.Pointer(name))
	var destination C.mach_port_t
	if result := C.ws_lookup(name, &destination); result != C.KERN_SUCCESS {
		return 0, nil, fmt.Errorf("sketchybar: look up %s: kern_return %d", service, int(result))
	}
	return uint32(destination), func() { C.ws_release_send(destination) }, nil
}

func (transport machTransport) Apply(ctx context.Context, arg []string) (string, error) {
	out, err := transport.exchange(ctx, arg, applyReplyWait)
	if errors.Is(err, ErrNoReply) && ctx.Err() == nil {
		return "", nil
	}
	return out, err
}

func (transport machTransport) Query(ctx context.Context, arg []string) (string, error) {
	return transport.exchange(ctx, arg, queryReplyWait)
}

func (transport machTransport) exchange(ctx context.Context, arg []string, wait time.Duration) (string, error) {
	start := time.Now()
	reply, err := transport.send(ctx, arg, wait)
	if err == nil {
		err = ReplyError(reply)
	}
	operation, outcome := "", "success"
	if len(arg) > 0 {
		operation = arg[0]
	}
	switch {
	case errors.Is(err, ErrNoReply):
		outcome = "unconfirmed"
	case err != nil:
		outcome = "error"
	}
	transport.logger.DebugContext(ctx, "sketchybar message completed", "program", "sketchybar",
		"transport", TransportMach, "operation", operation,
		"duration_ms", float64(time.Since(start).Microseconds())/1000, "outcome", outcome)
	return reply, err
}

func (transport machTransport) send(ctx context.Context, arg []string, wait time.Duration) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if deadline, ok := ctx.Deadline(); ok {
		wait = min(wait, time.Until(deadline))
	}
	message, err := EncodeMessage(arg)
	if err != nil {
		return "", err
	}
	destination, release, err := transport.connect()
	if err != nil {
		return "", err
	}
	defer release()
	var reply C.mach_port_t
	if result := C.ws_reply_port(&reply); result != C.KERN_SUCCESS {
		return "", fmt.Errorf("sketchybar: allocate reply port: kern_return %d", int(result))
	}
	defer C.ws_release_reply(reply)
	// Go memory may not be handed to mach_msg; the kernel copies this buffer on send.
	buffer := C.CBytes(message)
	defer C.free(buffer)
	result := C.ws_send(C.mach_port_t(destination), (*C.char)(buffer), C.uint32_t(len(message)), reply,
		C.uint32_t(sendTimeout.Milliseconds()))
	if result != C.MACH_MSG_SUCCESS {
		return "", fmt.Errorf("sketchybar: send to %s: mach_msg %#x", transport.service, uint32(result))
	}
	return receive(ctx, reply, time.Now().Add(wait))
}

func receive(ctx context.Context, port C.mach_port_t, deadline time.Time) (string, error) {
	for {
		if err := ctx.Err(); err != nil {
			return "", errors.Join(ErrNoReply, err)
		}
		remaining := time.Until(deadline)
		if remaining <= 0 {
			return "", ErrNoReply
		}
		slice := max(min(remaining, receiveSlice), time.Millisecond)
		var out *C.char
		var length C.size_t
		//nolint:gocritic // cgo rewrites pointer arguments into identical checks.
		result := C.ws_receive(port, C.uint32_t(slice.Milliseconds()), &out, &length)
		switch result {
		case C.MACH_MSG_SUCCESS:
			if out == nil {
				return "", nil
			}
			defer C.free(unsafe.Pointer(out))
			return C.GoStringN(out, C.int(length)), nil
		case C.MACH_RCV_TIMED_OUT:
			continue
		default:
			return "", fmt.Errorf("sketchybar: receive reply: mach_msg %#x", uint32(result))
		}
	}
}
