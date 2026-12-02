package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

func main() {

	listener, err := net.Listen("tcp", "0.0.0.0:6379")
	if err != nil {
		fmt.Println("Failed to bind to port 6379")
		os.Exit(1)
	}
	for {
		conn, err := listener.Accept()
		if err != nil {
			fmt.Println("Error accepting connection: ", err)
			continue
		}
		go handleConnection(conn)
	}
}

func handleConnection(conn net.Conn) {
	defer conn.Close()
	reader := bufio.NewReader(conn)
	for {
		cmd, args, err := parseRESPCommand(reader)
		if errors.Is(err, io.EOF) {
			return
		}
		if err != nil {
			fmt.Println("Error reading command:", err)
			return
		}
		fmt.Println(cmd, args, len(args))
		switch strings.ToUpper(cmd) {
		case "BLPOP":
			err = handleBLPOP(conn, args)
		case "LPOP":
			err = handleLPOP(conn, args)
		case "LRANGE":
			err = handleLRange(conn, args)
		case "RPUSH":
			err = handleRPush(conn, args)
		case "LPUSH":
			err = handleLPush(conn, args)
		case "LLEN":
			err = handleLLen(conn, args)
		case "SET":
			err = handleSet(conn, args)
		case "GET":
			err = handleGet(conn, args)
		case "ECHO":
			err = handleEcho(conn, args)
		case "PING":
			err = handlePing(conn, args)
		case "CONFIG":
			err = handleConfig(conn, args)
		default:
			err = handleUnknown(conn, args)
		}
		if err != nil {
			return
		}
	}
}

func handleConfig(conn net.Conn, args []string) error {
	if len(args) < 2 {
		if _, err := conn.Write([]byte("-ERR wrong number of arguments\r\n")); err != nil {
			return err
		}
		return nil
	}
	var err error
	configCmd := args[0]
	switch strings.ToUpper(configCmd) {
	case "GET":
		err = handleConfigGet(conn, args[1:])
	case "SET":
		err = handleConfigSet(conn, args[1:])
	default:
		err = handleUnknown(conn, args)
	}

	if err != nil {
		return err
	}
	return nil
}

func handleConfigGet(conn net.Conn, args []string) error {
	key := args[0]
	value, ok := rdpStore.Get(key)
	if !ok {
		if _, err := conn.Write([]byte("*0\r\n")); err != nil {
			return err
		}
		return nil
	}
	response := fmt.Sprintf("*2\r\n$%d\r\n%s\r\n$%d\r\n%s\r\n", len(key), key, len(value), value)
	if _, err := conn.Write([]byte(response)); err != nil {
		return err
	}
	return nil
}

func handleConfigSet(conn net.Conn, args []string) error {
	if len(args) < 2 {
		if _, err := conn.Write([]byte("-ERR wrong number of arguments\r\n")); err != nil {
			return err
		}
		return nil
	}
	key, value := args[0], args[1]
	rdpStore.Set(key, value)
	if _, err := conn.Write([]byte("+OK\r\n")); err != nil {
		return err
	}
	return nil
}

func handleBLPOP(conn net.Conn, args []string) error {
	var seconds float64 = 0
	var err error
	if len(args) < 1 {
		if _, err := conn.Write([]byte("-ERR wrong number of arguments\r\n")); err != nil {
			return err
		}
		return nil
	}
	listKey := args[0]
	if len(args) == 2 {
		seconds, err = strconv.ParseFloat(args[1], 64)
	}
	if err != nil {
		if _, err := conn.Write([]byte("-ERR cant parse pop argument\r\n")); err != nil {
			return err
		}
		return nil
	}
	if seconds < 0 {
		if _, err := conn.Write([]byte("-ERR value is out of range, must be positive\r\n")); err != nil {
			return err
		}
		return nil
	}
	var response string
	timeout := time.Duration(seconds * float64(time.Second))
	value, ch := store.WaitPopList(listKey)

	if ch != nil {
		if seconds == 0 {
			value = <-ch
		} else {
			select {
			case value = <-ch:
			case <-time.After(timeout):
				hasRemoved := store.RemoveWaiter(listKey, ch)
				if hasRemoved {
					response = "*-1\r\n"
					if _, err := conn.Write([]byte(response)); err != nil {
						return err
					}
					return nil
				} else {
					value = <-ch
				}
			}
		}

	}
	response = fmt.Sprintf("*2\r\n$%d\r\n%s\r\n$%d\r\n%s\r\n", len(listKey), listKey, len(value), value)
	if _, err := conn.Write([]byte(response)); err != nil {
		return err
	}
	return nil
}

func handleLPOP(conn net.Conn, args []string) error {
	var amount = 0
	var err error
	if len(args) < 1 {
		if _, err := conn.Write([]byte("-ERR wrong number of arguments\r\n")); err != nil {
			return err
		}
		return nil
	}
	listKey := args[0]
	if len(args) == 2 {
		amount, err = strconv.Atoi(args[1])
	}
	if err != nil {
		if _, err := conn.Write([]byte("-ERR cant parse pop argument\r\n")); err != nil {
			return err
		}
		return nil
	}
	if amount < 0 {
		if _, err := conn.Write([]byte("-ERR value is out of range, must be positive\r\n")); err != nil {
			return err
		}
		return nil
	}
	values, ok := store.PopList(listKey, amount)
	if !ok {
		if _, err := conn.Write([]byte("$-1\r\n")); err != nil {
			return err
		}
		return nil
	}
	var response string
	if len(values) > 1 {
		response = fmt.Sprintf("*%d\r\n", len(values))
		for _, value := range values {
			response += fmt.Sprintf("$%d\r\n%s\r\n", len(value), value)
		}
	} else {
		response = fmt.Sprintf("$%d\r\n%s\r\n", len(values[0]), values[0])
	}
	if _, err := conn.Write([]byte(response)); err != nil {
		return err
	}
	return nil
}

func handleLLen(conn net.Conn, args []string) error {
	if len(args) == 0 {
		if _, err := conn.Write([]byte("-ERR wrong number of arguments\r\n")); err != nil {
			return err
		}
		return nil
	}

	key := args[0]
	length, ok := store.GetListLength(key)
	if !ok {
		if _, err := conn.Write([]byte(":0\r\n")); err != nil {
			return err
		}
		return nil
	}
	response := fmt.Sprintf(":%d\r\n", length)
	if _, err := conn.Write([]byte(response)); err != nil {
		return err
	}
	return nil
}

func handleLRange(conn net.Conn, args []string) error {
	if len(args) < 3 {
		if _, err := conn.Write([]byte("-ERR wrong number of arguments\r\n")); err != nil {
			return err
		}
		return nil
	}
	key, startString, stopString := args[0], args[1], args[2]
	start, err := strconv.Atoi(startString)
	if err != nil {
		return err
	}
	stop, err := strconv.Atoi(stopString)
	if err != nil {
		return err
	}
	list, ok := store.GetList(key, start, stop)
	if !ok {
		if _, err := conn.Write([]byte("*0\r\n")); err != nil {
			return err
		}
		return nil
	}
	var response string
	length := len(list)
	if length == 0 {
		response = "*0\r\n"
	} else {
		response = "*" + strconv.Itoa(length) + "\r\n"
		for _, w := range list {
			response += "$" + strconv.Itoa(len(w)) + "\r\n" + w + "\r\n"
		}
	}
	if _, err := conn.Write([]byte(response)); err != nil {
		return err
	}
	return nil
}

func handleRPush(conn net.Conn, args []string) error {
	if len(args) < 2 {
		if _, err := conn.Write([]byte("-ERR wrong number of arguments\r\n")); err != nil {
			return err
		}
		return nil
	}
	listKey, values := args[0], args[1:]
	length := store.AppendList(listKey, values)
	response := fmt.Sprintf(":%d\r\n", length)
	if _, err := conn.Write([]byte(response)); err != nil {
		return err
	}
	return nil
}
func handleLPush(conn net.Conn, args []string) error {
	if len(args) < 2 {
		if _, err := conn.Write([]byte("-ERR wrong number of arguments\r\n")); err != nil {
			return err
		}
		return nil
	}
	listKey, values := args[0], args[1:]
	length := store.PrependList(listKey, values)
	response := fmt.Sprintf(":%d\r\n", length)
	if _, err := conn.Write([]byte(response)); err != nil {
		return err
	}
	return nil
}

func handleSet(conn net.Conn, args []string) error {
	if len(args) < 2 {
		if _, err := conn.Write([]byte("-ERR wrong number of arguments\r\n")); err != nil {
			return err
		}
		return nil
	}
	key, value := args[0], args[1]
	store.Set(key, value)
	if len(args) == 2 {
		store.DeleteExpiry(key)
	}
outer:
	for i := 2; i < len(args); i++ {
		switch strings.ToUpper(args[i]) {
		case "PX":
			expiryTime, err := strconv.Atoi(args[i+1])
			if err != nil {
				return err
			}
			dateOfExpiry := time.Now().Add(time.Duration(expiryTime) * time.Millisecond)

			fmt.Println("dateOfExpiry", dateOfExpiry)
			store.SetExpiry(key, dateOfExpiry)
			break outer
		case "EX":
			expiryTime, err := strconv.Atoi(args[i+1])
			if err != nil {
				return err
			}
			dateOfExpiry := time.Now().Add(time.Duration(expiryTime) * time.Second)
			store.SetExpiry(key, dateOfExpiry)
			break outer
		default:
			store.DeleteExpiry(key)
		}

	}
	if _, err := conn.Write([]byte("+OK\r\n")); err != nil {
		return err
	}
	return nil
}

func handleGet(conn net.Conn, args []string) error {
	if len(args) < 1 {
		if _, err := conn.Write([]byte("-ERR wrong number of arguments\r\n")); err != nil {
			return err
		}
		return nil
	}
	key := args[0]
	value, ok := store.Get(key)
	if !ok {
		if _, err := conn.Write([]byte("$-1\r\n")); err != nil {
			return err
		}
		return nil
	}
	dateOfExpiry, ok := store.GetExpiry(key)
	fmt.Println("Now", time.Now())
	fmt.Println("Expiry", dateOfExpiry)
	if ok && dateOfExpiry.Before(time.Now()) {
		if _, err := conn.Write([]byte("$-1\r\n")); err != nil {
			return err
		}
		return nil
	}
	response := fmt.Sprintf("$%d\r\n%s\r\n", len(value), value)
	if _, err := conn.Write([]byte(response)); err != nil {
		return err
	}
	return nil
}

func handleEcho(conn net.Conn, args []string) error {
	var text string
	for _, w := range args {
		text = text + w
	}
	response := "$" + strconv.Itoa(len(text)) + "\r\n" + text + "\r\n"
	fmt.Println(response)
	if _, err := conn.Write([]byte(response)); err != nil {
		return err
	}
	return nil
}

func handlePing(conn net.Conn, args []string) error {
	if _, err := conn.Write([]byte("+PONG\r\n")); err != nil {
		return err
	}
	return nil
}

func handleUnknown(conn net.Conn, args []string) error {
	if _, err := conn.Write([]byte("-ERR Unkown command\r\n")); err != nil {
		return err
	}
	return nil
}

func parseRESPCommand(reader *bufio.Reader) (string, []string, error) {
	line, err := reader.ReadString('\n')
	if err != nil {
		return "", nil, err
	}
	line = strings.TrimSuffix(line, "\r\n")
	if len(line) == 0 || line[0] != '*' {
		return "", nil, errors.New("expected '*'")
	}
	count, err := strconv.Atoi(line[1:])
	if err != nil {
		return "", nil, err
	}

	parts := make([]string, 0, count)
	for i := 0; i < count; i++ {
		line, err := reader.ReadString('\n')
		if err != nil {
			return "", nil, err
		}
		line = strings.TrimSuffix(line, "\r\n")
		if len(line) == 0 || line[0] != '$' {
			return "", nil, errors.New("expected '$'")
		}
		size, err := strconv.Atoi(line[1:])
		if err != nil || size < 0 {
			return "", nil, errors.New("bad length")
		}

		// read exactly that many bytes, plus the "\r\n" after them
		data := make([]byte, size+2)
		if _, err := io.ReadFull(reader, data); err != nil {
			return "", nil, err
		}
		parts = append(parts, string(data[:size]))
	}

	if len(parts) == 0 {
		return "", nil, errors.New("empty command")
	}
	return parts[0], parts[1:], nil
}
