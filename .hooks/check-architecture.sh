#!/usr/bin/env bash
set -euo pipefail

failed=0
module='github.com/red060324/XiaoLanHe/internal'

while IFS= read -r file; do
  case "$file" in
    internal/adapter/mysql/*|internal/adapter/mysqltx/*|*/repository/mysql/*)
      echo "legacy MySQL package must not exist in PostgreSQL-unified architecture: $file" >&2
      failed=1
      ;;
    internal/knowledge/repository/lightrag/*|internal/knowledge/importer/*)
      echo "legacy LightRAG/importer package must not exist in Graphiti-unified architecture: $file" >&2
      failed=1
      ;;
  esac

  case "$file" in
    internal/usecase/*|*/usecase/*)
      if rg -n '"(database/sql|github.com/(cloudwego/(eino|hertz)|go-sql-driver/mysql|jackc/pgx|redis/go-redis))' "$file"; then
        echo "forbidden framework/driver import in Clean Architecture core: $file" >&2
        failed=1
      fi
      if rg -n '"'"$module"'/([^"/]*/)?(adapter|entry|presenter|config|storage)(/|\")' "$file"; then
        echo "usecase imports an outer layer: $file" >&2
        failed=1
      fi
      ;;
    internal/entity/*|*/entity/*)
      if rg -n '"(database/sql|github.com/(cloudwego/(eino|hertz)|go-sql-driver/mysql|jackc/pgx|redis/go-redis))' "$file"; then
        echo "forbidden framework/driver import in entity: $file" >&2
        failed=1
      fi
      if rg -n '"'"$module"'/([^"/]*/)?(adapter|entry|presenter|usecase|config|storage)(/|\")' "$file"; then
        echo "entity imports an outer layer: $file" >&2
        failed=1
      fi
      ;;
    internal/presenter/*|*/presenter/*)
      if rg -n '"'"$module"'/([^"/]*/)?(adapter|entry|config|storage)(/|\")' "$file"; then
        echo "presenter imports an outer layer: $file" >&2
        failed=1
      fi
      ;;
    internal/adapter/*|*/adapter/*)
      if rg -n '"'"$module"'/([^"/]*/)?(entry|presenter|config)(/|\")' "$file"; then
        echo "adapter imports an HTTP/composition layer: $file" >&2
        failed=1
      fi
      ;;
  esac

  if rg -n '"github\.com/go-sql-driver/mysql|"github\.com/red060324/XiaoLanHe/internal/([^"]*/)?(adapter/mysql|adapter/mysqltx|repository/mysql)(/|")' "$file"; then
    echo "forbidden legacy MySQL dependency: $file" >&2
    failed=1
  fi

  if rg -n '"github\.com/red060324/XiaoLanHe/internal/knowledge/(repository/lightrag|importer)(/|")' "$file"; then
    echo "forbidden legacy LightRAG or knowledge importer dependency: $file" >&2
    failed=1
  fi

  if rg -n '"github\.com/milvus-io/|"github\.com/[^"]*milvus' "$file"; then
    echo "forbidden legacy Milvus dependency: $file" >&2
    failed=1
  fi
done < <(find internal -type f -name '*.go' ! -name '*_test.go' | sort)

while IFS= read -r file; do
  if rg -n '"github\.com/go-sql-driver/mysql|"github\.com/red060324/XiaoLanHe/internal/([^"]*/)?(adapter/mysql|adapter/mysqltx|repository/mysql)(/|")' "$file"; then
    echo "forbidden legacy MySQL dependency in command: $file" >&2
    failed=1
  fi
  if rg -n '"github\.com/red060324/XiaoLanHe/internal/([^"]*/)?(adapter/postgres|repository/postgres)(/|")' "$file"; then
    echo "command must wire storage through internal/storage instead of importing concrete postgres packages directly: $file" >&2
    failed=1
  fi
  if rg -n '"github\.com/red060324/XiaoLanHe/internal/knowledge/(repository/lightrag|importer)(/|")' "$file"; then
    echo "forbidden legacy LightRAG or knowledge importer dependency in command: $file" >&2
    failed=1
  fi
  if rg -n '"github\.com/milvus-io/|"github\.com/[^"]*milvus' "$file"; then
    echo "forbidden legacy Milvus dependency in command: $file" >&2
    failed=1
  fi
done < <(find cmd -type f -name '*.go' ! -name '*_test.go' | sort)

exit "$failed"
