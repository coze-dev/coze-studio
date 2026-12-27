/*
 * Copyright 2025 coze-dev Authors
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

package encrypt

import (
	"bytes"
	"crypto/aes"
	"encoding/base64"
	"testing"

	"github.com/bytedance/mockey"
	"github.com/stretchr/testify/assert"
)

func TestDecryptByAES(t *testing.T) {
	mockey.PatchConvey("unsafe encryption compatibility", t, func() {
		secret := "test_secret_1234"
		plaintext := []byte("test_plaintext")

		encrypted, err := UnsafeEncryptByAES(plaintext, secret)
		assert.NoError(t, err)

		decrypted, err := DecryptByAES(encrypted, secret)
		assert.NoError(t, err)
		assert.Equal(t, plaintext, decrypted)
	})

	mockey.PatchConvey("safe encryption", t, func() {
		secret := "test_secret_1234"
		plaintext := []byte("test_plaintext")

		encrypted, err := EncryptByAES(plaintext, secret)
		assert.NoError(t, err)

		decrypted, err := DecryptByAES(encrypted, secret)
		assert.NoError(t, err)
		assert.Equal(t, plaintext, decrypted)
	})
}

func TestDecryptByAESRejectsInvalidPayload(t *testing.T) {
	secret := "test_secret_1234"

	testCases := []struct {
		name string
		raw  string
	}{
		{
			name: "null payload",
			raw:  "null",
		},
		{
			name: "missing iv",
			raw:  `{"version":"aes-cbc-v1","iv":null,"encrypted_data":"MDEyMzQ1Njc4OWFiY2RlZg=="}`,
		},
		{
			name: "short iv",
			raw:  `{"version":"aes-cbc-v1","iv":"AQID","encrypted_data":"MDEyMzQ1Njc4OWFiY2RlZg=="}`,
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			data := base64.RawURLEncoding.EncodeToString([]byte(tc.raw))
			assert.NotPanics(t, func() {
				_, err := DecryptByAES(data, secret)
				assert.Error(t, err)
			})
		})
	}
}

func TestPKCS7UnPadding(t *testing.T) {
	testCases := []struct {
		name    string
		input   []byte
		want    []byte
		wantErr bool
	}{
		{
			name:    "empty input",
			input:   nil,
			wantErr: true,
		},
		{
			name:    "zero padding",
			input:   []byte{0},
			wantErr: true,
		},
		{
			name:    "padding larger than block size",
			input:   bytes.Repeat([]byte{17}, 2*aes.BlockSize),
			wantErr: true,
		},
		{
			name:    "inconsistent padding bytes",
			input:   []byte{1, 1, 2},
			wantErr: true,
		},
		{
			name:  "valid padding",
			input: append([]byte("hello"), bytes.Repeat([]byte{11}, 11)...),
			want:  []byte("hello"),
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := pkcs7UnPadding(tc.input)
			if tc.wantErr {
				assert.Error(t, err)
				return
			}
			assert.NoError(t, err)
			assert.Equal(t, tc.want, got)
		})
	}
}
