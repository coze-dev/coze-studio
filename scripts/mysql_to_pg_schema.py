#!/usr/bin/env python3
"""Convert Coze Studio MySQL schema.sql to PostgreSQL schema.sql.

Source : docker/volumes/mysql/schema.sql
Target : docker/volumes/postgres/schema.sql
"""
import re
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent
SRC = ROOT / "docker/volumes/mysql/schema.sql"
DST = ROOT / "docker/volumes/postgres/schema.sql"

MYSQL_STR = r"'(?:[^'\\]|\\.|'')*'"


def unquote_mysql(s: str) -> str:
    """s includes surrounding single quotes."""
    body = s[1:-1]
    body = body.replace("''", "'")
    body = re.sub(r"\\(.)", lambda m: {"n": "\n", "r": "\r", "t": "\t", "0": "\0"}.get(m.group(1), m.group(1)), body)
    return body


def sql_literal(s: str) -> str:
    return "'" + s.replace("'", "''") + "'"


def parse_index_col(c: str):
    m = re.match(r"^`(\w+)`\s*(?:\(\d+\))?\s*(ASC|DESC)?\s*$", c.strip(), re.I)
    if not m:
        raise ValueError(f"cannot parse index column: {c!r}")
    return m.group(1), (m.group(2) or "").upper()


def split_top_level(body: str):
    parts, cur, depth, quote = [], [], 0, None
    i = 0
    while i < len(body):
        ch = body[i]
        if quote:
            cur.append(ch)
            if quote == "'" and ch == "\\" and i + 1 < len(body):
                cur.append(body[i + 1])
                i += 2
                continue
            if ch == quote:
                # doubled quote inside mysql string
                if quote == "'" and i + 1 < len(body) and body[i + 1] == "'":
                    cur.append(body[i + 1])
                    i += 2
                    continue
                quote = None
        elif ch in ("'", '"', "`"):
            quote = ch
            cur.append(ch)
        elif ch == "(":
            depth += 1
            cur.append(ch)
        elif ch == ")":
            depth -= 1
            cur.append(ch)
        elif ch == "," and depth == 0:
            parts.append("".join(cur).strip())
            cur = []
        else:
            cur.append(ch)
        i += 1
    parts.append("".join(cur).strip())
    return parts


TYPE_MAP = {
    "bigint": "BIGINT",
    "int": "INTEGER",
    "integer": "INTEGER",
    "mediumint": "INTEGER",
    "smallint": "SMALLINT",
    "tinyint": "SMALLINT",
    "bool": "BOOLEAN",
    "boolean": "BOOLEAN",
    "text": "TEXT",
    "tinytext": "TEXT",
    "mediumtext": "TEXT",
    "longtext": "TEXT",
    "json": "JSONB",
    "longblob": "BYTEA",
    "mediumblob": "BYTEA",
    "blob": "BYTEA",
    "datetime": "TIMESTAMPTZ",
    "timestamp": "TIMESTAMPTZ",
    "date": "DATE",
    "float": "REAL",
    "double": "DOUBLE PRECISION",
}


def map_type(base: str, args: str | None) -> str:
    b = base.lower()
    if b in ("varchar", "char"):
        n = args or "255"
        return f"VARCHAR({n})"
    if b == "decimal" or b == "numeric":
        return f"NUMERIC({args})" if args else "NUMERIC"
    if b == "tinyint":
        # TINYINT(1) is historically used as boolean, but Go models for
        # flags that are bool are typed `bool` while MySQL `bool` maps to
        # tinyint(1). All column definitions using `bool` go through
        # map_type("bool") -> BOOLEAN; tinyint columns are numeric status
        # codes in Go models (int32/int64), so use SMALLINT.
        return "SMALLINT"
    if b in TYPE_MAP:
        return TYPE_MAP[b]
    raise ValueError(f"unsupported type: {base}({args})")


def parse():
    lines = SRC.read_text(encoding="utf-8").splitlines()
    tables = []
    for raw in lines:
        line = raw.strip()
        if not line.startswith("CREATE TABLE"):
            continue
        m = re.match(r"^CREATE TABLE IF NOT EXISTS `(\w+)` \((.*)\)\s*ENGINE=InnoDB(.*?);?$", line)
        if not m:
            raise ValueError(f"cannot parse: {line[:120]}")
        tname, body, tail = m.groups()
        tail_clean = re.sub(rf"COMMENT {MYSQL_STR}", "", tail)
        table_comment = None
        cm = re.search(rf"COMMENT ({MYSQL_STR})", tail)
        if cm:
            table_comment = unquote_mysql(cm.group(1))
        auto_inc = None
        am = re.search(r"AUTO_INCREMENT\s+(\d+)", tail_clean)
        if am:
            auto_inc = int(am.group(1))

        columns = []
        pk = None
        indexes = []
        for part in split_top_level(body):
            if part.startswith("`"):
                cm_col = re.match(r"^`(\w+)`\s+(.*)$", part, re.S)
                cname, rest = cm_col.groups()
                comment = None
                crm = re.search(rf"COMMENT ({MYSQL_STR})", rest)
                if crm:
                    comment = unquote_mysql(crm.group(1))
                    rest_wo = rest[: crm.start()] + rest[crm.end():]
                else:
                    rest_wo = rest
                rest_wo = re.sub(r"\bCOLLATE\s+\w+", "", rest_wo, flags=re.I)
                is_auto = bool(re.search(r"\bAUTO_INCREMENT\b", rest_wo, re.I))
                rest_wo = re.sub(r"\bAUTO_INCREMENT\b", "", rest_wo, flags=re.I)
                not_null = bool(re.search(r"\bNOT NULL\b", rest_wo, re.I))
                rest_wo = re.sub(r"\bNOT NULL\b", "", rest_wo, flags=re.I)
                rest_wo = re.sub(r"\bNULL\b", "", rest_wo, flags=re.I)

                default = None
                dm = re.search(rf"\bDEFAULT\s+({MYSQL_STR}|[^\s,]+)", rest_wo, re.I)
                if dm:
                    default = dm.group(1)
                    rest_wo = rest_wo[: dm.start()] + rest_wo[dm.end():]
                if default is not None and default.upper() == "NULL":
                    default = None

                rest_wo = re.sub(r"\bUNSIGNED\b", "", rest_wo, flags=re.I).strip()
                tm = re.match(r"^([a-zA-Z]+)(?:\(([^)]*)\))?", rest_wo)
                if not tm:
                    raise ValueError(f"cannot parse column type: {tname}.{cname}: {rest_wo}")
                base, args = tm.group(1), tm.group(2)
                leftover = rest_wo[tm.end():].strip()
                if leftover:
                    raise ValueError(f"unparsed column tail: {tname}.{cname}: {leftover!r}")

                pgtype = map_type(base, args)
                # Go models for user/space declare `DeletedAt gorm.DeletedAt`
                # (sql.NullTime), so these columns must be timestamps, not
                # the legacy MySQL millisecond bigint.
                if tname in ("user", "space") and cname == "deleted_at":
                    pgtype = "TIMESTAMPTZ"
                if is_auto:
                    pgtype += " GENERATED BY DEFAULT AS IDENTITY"

                ddl = f'    "{cname}" {pgtype}'
                if default is not None:
                    if pgtype == "BOOLEAN" and default in ("0", "1", "'0'", "'1'"):
                        default = "TRUE" if default.strip("'") == "1" else "FALSE"
                    ddl += f" DEFAULT {default}"
                if not_null:
                    ddl += " NOT NULL"
                columns.append(ddl)
                columns_meta = (cname, comment)
                # store comments separately
                if comment is not None:
                    column_comments.append((tname, cname, comment))
            elif part.upper().startswith("PRIMARY KEY"):
                cm2 = re.match(r"PRIMARY KEY\s*\((.+)\)", part, re.I)
                pk = [c.strip().strip("`") for c in cm2.group(1).split(",")]
            elif part.upper().startswith("UNIQUE INDEX") or part.upper().startswith("UNIQUE KEY"):
                im = re.match(r"UNIQUE (?:INDEX|KEY)\s+`(\w+)`\s*\((.+)\)", part, re.I)
                cols = [parse_index_col(c) for c in im.group(2).split(",")]
                indexes.append((True, im.group(1), cols))
            elif part.upper().startswith("INDEX") or part.upper().startswith("KEY"):
                im = re.match(r"(?:INDEX|KEY)\s+`(\w+)`\s*\((.+)\)", part, re.I)
                cols = [parse_index_col(c) for c in im.group(2).split(",")]
                indexes.append((False, im.group(1), cols))
            else:
                raise ValueError(f"unparsed table part in {tname}: {part[:120]}")

        # Columns present in atlas/opencoze_latest_schema.hcl but missing from
        # the stale docker/volumes/mysql/schema.sql snapshot.
        if tname == "conversation":
            columns.append('    "user_id" VARCHAR(255) DEFAULT \'\' NOT NULL')
            column_comments.append((tname, "user_id", "user id with runtime"))

        if pk:
            columns.append("    PRIMARY KEY (" + ", ".join(f'"{c}"' for c in pk) + ")")
        tables.append(
            dict(
                name=tname,
                columns=columns,
                indexes=indexes,
                comment=table_comment,
                auto_inc=auto_inc,
                pk=pk,
            )
        )
    return tables


column_comments = []


def main():
    tables = parse()
    # index names must be unique within a schema in PostgreSQL
    used = set()
    for t in tables:
        new_indexes = []
        for unique, name, cols in t["indexes"]:
            idx_name = name
            if idx_name in used:
                idx_name = f'{t["name"]}_{name}'
            if idx_name in used:
                n = 2
                while f'{t["name"]}_{name}_{n}' in used:
                    n += 1
                idx_name = f'{t["name"]}_{name}_{n}'
            if len(idx_name.encode()) > 63:
                idx_name = idx_name[:63]
            used.add(idx_name)
            new_indexes.append((unique, idx_name, cols))
        t["indexes"] = new_indexes

    out = []
    out.append("-- Coze Studio business schema for PostgreSQL (converted from docker/volumes/mysql/schema.sql)")
    out.append("-- Generated for PostgreSQL 16/17/18")
    out.append("")
    out.append("CREATE EXTENSION IF NOT EXISTS vector;")
    out.append("CREATE EXTENSION IF NOT EXISTS pg_trgm;")
    out.append("")

    for t in tables:
        out.append(f"-- Table: {t['name']}")
        out.append(f'CREATE TABLE IF NOT EXISTS "{t["name"]}" (')
        out.append(",\n".join(t["columns"]))
        out.append(");")
        if t["comment"]:
            out.append(f'COMMENT ON TABLE "{t["name"]}" IS {sql_literal(t["comment"])};')
        if t["auto_inc"] is not None:
            pkcol = t["pk"][0] if t["pk"] else "id"
            out.append(
                f'ALTER TABLE "{t["name"]}" ALTER COLUMN "{pkcol}" RESTART WITH {t["auto_inc"]};'
            )
        for unique, name, cols in t["indexes"]:
            uq = "UNIQUE " if unique else ""
            collist = ", ".join(f'"{c}"' + (f" {d}" if d else "") for c, d in cols)
            out.append(f'CREATE {uq}INDEX IF NOT EXISTS "{name}" ON "{t["name"]}" ({collist});')
        out.append("")

    for tname, cname, comment in column_comments:
        out.append(f'COMMENT ON COLUMN "{tname}"."{cname}" IS {sql_literal(comment)};')

    out.append("")
    DST.parent.mkdir(parents=True, exist_ok=True)
    DST.write_text("\n".join(out) + "\n", encoding="utf-8")
    print(f"generated {DST} with {len(tables)} tables, {len(used)} indexes")


if __name__ == "__main__":
    main()
