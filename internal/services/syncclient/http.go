package syncclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
)

func (s *Service) doJSON(ctx context.Context, method string, endpoint string, token string, input any, output any) error {
	var body io.Reader
	if input != nil {
		encoded, err := json.Marshal(input)
		if err != nil {
			return err
		}
		body = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, endpoint, body)
	if err != nil {
		return err
	}
	if input != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := s.client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return decodeAPIError(response)
	}
	if output == nil || response.StatusCode == http.StatusNoContent {
		return nil
	}
	if err := json.NewDecoder(response.Body).Decode(output); err != nil {
		return fmt.Errorf("decode sync response: %w", err)
	}
	return nil
}

func (s *Service) uploadBook(ctx context.Context, profileToken string, baseURL string, bookKey string, title string, author string, path string, public bool) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()

	reader, writer := io.Pipe()
	multipartWriter := multipart.NewWriter(writer)
	writeResult := make(chan error, 1)
	go func() {
		defer close(writeResult)
		if err := multipartWriter.WriteField("bookKey", bookKey); err != nil {
			_ = writer.CloseWithError(err)
			writeResult <- err
			return
		}
		if err := multipartWriter.WriteField("title", title); err != nil {
			_ = writer.CloseWithError(err)
			writeResult <- err
			return
		}
		if err := multipartWriter.WriteField("author", author); err != nil {
			_ = writer.CloseWithError(err)
			writeResult <- err
			return
		}
		// 上传会先于元数据增量同步发生，因此在 multipart 中同步携带可见性，避免短暂公开私有书籍。
		if err := multipartWriter.WriteField("public", fmt.Sprintf("%t", public)); err != nil {
			_ = writer.CloseWithError(err)
			writeResult <- err
			return
		}
		part, err := multipartWriter.CreateFormFile("file", filepath.Base(path))
		if err == nil {
			_, err = io.Copy(part, file)
		}
		if closeErr := multipartWriter.Close(); err == nil {
			err = closeErr
		}
		_ = writer.CloseWithError(err)
		writeResult <- err
	}()

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/v1/books", reader)
	if err != nil {
		_ = reader.CloseWithError(err)
		_ = writer.CloseWithError(err)
		<-writeResult
		return err
	}
	request.Header.Set("Content-Type", multipartWriter.FormDataContentType())
	request.Header.Set("Authorization", "Bearer "+profileToken)
	response, requestErr := s.client.Do(request)
	_ = reader.Close()
	writeErr := <-writeResult
	if requestErr != nil {
		return requestErr
	}
	defer response.Body.Close()
	if writeErr != nil {
		return writeErr
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return decodeAPIError(response)
	}
	return nil
}

func (s *Service) downloadBook(ctx context.Context, profileToken string, baseURL string, bookKey string, destination string) error {
	endpoint := baseURL + "/v1/books/" + url.PathEscape(bookKey) + "/content"
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return err
	}
	request.Header.Set("Authorization", "Bearer "+profileToken)
	response, err := s.client.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return decodeAPIError(response)
	}
	if err := os.MkdirAll(filepath.Dir(destination), 0o750); err != nil {
		return err
	}
	temporary, err := os.CreateTemp(filepath.Dir(destination), ".download-*.txt")
	if err != nil {
		return err
	}
	temporaryPath := temporary.Name()
	defer os.Remove(temporaryPath)
	written, copyErr := io.Copy(temporary, io.LimitReader(response.Body, (512<<20)+1))
	closeErr := temporary.Close()
	if copyErr != nil || closeErr != nil {
		return errors.New("unable to save downloaded book")
	}
	if written > 512<<20 {
		return errors.New("downloaded book exceeds 512 MB safety limit")
	}
	if err := os.Chmod(temporaryPath, 0o640); err != nil {
		return err
	}
	return os.Rename(temporaryPath, destination)
}

func decodeAPIError(response *http.Response) error {
	var payload struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&payload); err == nil && payload.Error.Message != "" {
		return fmt.Errorf("%s: %s", payload.Error.Code, payload.Error.Message)
	}
	return fmt.Errorf("sync server returned HTTP %d", response.StatusCode)
}
