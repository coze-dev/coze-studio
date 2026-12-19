#!/bin/bash

# License header content
APACHE_LICENSE_HEADER="/*
 * Copyright 2025 coze-dev Authors
 *
 * Licensed under the Apache License, Version 2.0 (the \"License\");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an \"AS IS\" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */"

SHELL_LICENSE_HEADER="#
# Copyright 2025 coze-dev Authors
#
# Licensed under the Apache License, Version 2.0 (the \"License\");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an \"AS IS\" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.
#"

# Header for files newly created in this repository.
# Apache-2.0 §4(c) requires keeping the original copyright notices of modified
# files, so existing coze-dev headers are never rewritten; brand new files
# carry the Newcoze copyright instead.
NEWCOZE_LICENSE_HEADER="/*
 * Copyright 2026 newcoze Authors
 *
 * Licensed under the Apache License, Version 2.0 (the \"License\");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *     http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an \"AS IS\" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */"

NEWCOZE_SHELL_LICENSE_HEADER="#
# Copyright 2026 newcoze Authors
#
# Licensed under the Apache License, Version 2.0 (the \"License\");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an \"AS IS\" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.
#"

# File extensions that require license headers
declare -a FILE_EXTENSIONS=("go" "ts" "tsx" "js" "jsx" "sh")

# Function to check if file already has license header
# Any "Copyright <year> ... Authors" header counts as present: legacy coze-dev
# headers are never rewritten, and newcoze headers are never duplicated.
has_license_header() {
    local file="$1"
    local ext="${file##*.}"
    
    case "$ext" in
        "go"|"ts"|"tsx"|"js"|"jsx")
            # Check for /* Copyright pattern within first 10 lines
            head -n 10 "$file" | grep -qE "Copyright [0-9]{4} .+ Authors"
            ;;
        "sh")
            # Check for # Copyright pattern within first 15 lines (accounting for shebang)
            head -n 15 "$file" | grep -qE "Copyright [0-9]{4} .+ Authors"
            ;;
        *)
            return 1
            ;;
    esac
}

# Function to add license header to file
# $2 = "new" for files newly added to the repository, anything else = legacy
add_license_header() {
    local file="$1"
    local kind="${2:-legacy}"
    local ext="${file##*.}"
    local temp_file=$(mktemp)
    local c_header="$APACHE_LICENSE_HEADER"
    local sh_header="$SHELL_LICENSE_HEADER"

    if [[ "$kind" == "new" ]]; then
        c_header="$NEWCOZE_LICENSE_HEADER"
        sh_header="$NEWCOZE_SHELL_LICENSE_HEADER"
    fi
    
    case "$ext" in
        "go"|"ts"|"tsx"|"js"|"jsx")
            # Add C-style comment header
            echo "$c_header" > "$temp_file"
            echo "" >> "$temp_file"
            cat "$file" >> "$temp_file"
            ;;
        "sh")
            # Handle shell files with potential shebang
            if head -n 1 "$file" | grep -q "^#!"; then
                # Preserve shebang
                head -n 1 "$file" > "$temp_file"
                echo "$sh_header" >> "$temp_file"
                echo "" >> "$temp_file"
                tail -n +2 "$file" >> "$temp_file"
            else
                # No shebang
                echo "$SHELL_LICENSE_HEADER" > "$temp_file"
                echo "" >> "$temp_file"
                cat "$file" >> "$temp_file"
            fi
            ;;
        *)
            echo "Unsupported file extension: $ext"
            rm "$temp_file"
            return 1
            ;;
    esac
    
    # Replace original file with modified version
    mv "$temp_file" "$file"
    return 0
}

# Function to check if file is a text file and should be processed
should_process_file() {
    local file="$1"
    local ext="${file##*.}"

    # Skip Rush-managed standard scripts: Rush validates their exact contents on "rush install".
    case "$file" in
        common/scripts/*)
            return 1
            ;;
    esac
    
    # Check if extension is in our list
    for supported_ext in "${FILE_EXTENSIONS[@]}"; do
        if [[ "$ext" == "$supported_ext" ]]; then
            return 0
        fi
    done
    return 1
}

# Main function
main() {
    local files_modified=0
    local kind
    
    # Get list of staged files
    staged_files=$(git diff --cached --name-only --diff-filter=ACM)

    # Files newly added to the repository get the Newcoze copyright header;
    # every other file keeps the legacy coze-dev header.
    added_files=$(git diff --cached --name-only --diff-filter=A)
    
    if [[ -z "$staged_files" ]]; then
        echo "No staged files to process"
        exit 0
    fi
    
    echo "Checking license headers for staged files..."
    
    while IFS= read -r file; do
        # Skip if file doesn't exist (might be deleted)
        [[ ! -f "$file" ]] && continue
        
        # Skip if file shouldn't be processed
        if ! should_process_file "$file"; then
            continue
        fi
        
        echo "Checking: $file"
        
        # Check if file already has license header
        if has_license_header "$file"; then
            echo "  ✓ License header present"
        else
            kind="legacy"
            if grep -qxF "$file" <<< "$added_files"; then
                kind="new"
            fi
            echo "  + Adding license header ($kind)"
            if add_license_header "$file" "$kind"; then
                # Add the modified file back to staging
                git add "$file"
                files_modified=$((files_modified + 1))
                echo "  ✓ License header added and file re-staged"
            else
                echo "  ✗ Failed to add license header"
                exit 1
            fi
        fi
    done <<< "$staged_files"
    
    if [[ $files_modified -gt 0 ]]; then
        echo ""
        echo "Added license headers to $files_modified file(s) and re-staged them for commit."
    else
        echo ""
        echo "All staged files already have proper license headers."
    fi
}

# Run main function
main "$@"