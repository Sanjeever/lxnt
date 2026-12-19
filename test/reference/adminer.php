<?php
// 每个阶段使用新会话，所有 SQL 都经宿主回环端口提交到 Adminer。
$client = curl_init();
curl_setopt_array($client, [
    CURLOPT_COOKIEFILE => '',
    CURLOPT_RETURNTRANSFER => true,
    CURLOPT_PROXY => '',
    CURLOPT_TIMEOUT => 15,
]);

function page(string $path, ?array $fields = null): DOMXPath {
    global $client;
    curl_setopt($client, CURLOPT_URL, 'http://127.0.0.1:8080/' . $path);
    if ($fields === null) {
        curl_setopt($client, CURLOPT_HTTPGET, true);
    } else {
        curl_setopt($client, CURLOPT_POSTFIELDS, http_build_query($fields));
    }
    $html = curl_exec($client);
    $status = curl_getinfo($client, CURLINFO_RESPONSE_CODE);
    if ($html === false || $status != 200) {
        throw new RuntimeException("Adminer HTTP $status " . curl_error($client));
    }
    $doc = new DOMDocument();
    $doc->loadHTML($html, LIBXML_NONET | LIBXML_NOERROR | LIBXML_NOWARNING);
    $xpath = new DOMXPath($doc);
    $error = $xpath->query("//*[contains(concat(' ', normalize-space(@class), ' '), ' error ')]")->item(0);
    if ($error) {
        throw new RuntimeException(trim($error->textContent));
    }
    return $xpath;
}

function token(DOMXPath $page): string {
    $value = $page->evaluate("string(//input[@name='token']/@value)");
    if ($value === '') {
        throw new RuntimeException('Missing Adminer form token');
    }
    return $value;
}

$login = page('');
$sql = '?pgsql=db&username=postgres&db=postgres&ns=public&sql=';
// 登录请求会重定向到数据库首页。只访问已知的本地 SQL 表单。
curl_setopt($client, CURLOPT_POSTFIELDS, http_build_query([
    'token' => token($login),
    'auth' => ['driver' => 'pgsql', 'server' => 'db', 'username' => 'postgres', 'password' => 'example', 'db' => 'postgres'],
]));
if (curl_exec($client) === false || !in_array(curl_getinfo($client, CURLINFO_RESPONSE_CODE), [302, 303], true)) {
    throw new RuntimeException('Adminer login failed');
}
$form = page($sql);
if (!$form->query("//textarea[@name='query']")->length) {
    throw new RuntimeException('Expected the PostgreSQL query form');
}
if ($argv[1] === 'commit') {
    $query = <<<'SQL'
BEGIN;
CREATE TABLE lxnt_probe (marker text NOT NULL);
COMMENT ON TABLE lxnt_probe IS 'Adminer restart check';
COMMENT ON COLUMN lxnt_probe.marker IS 'Value committed before restarting PostgreSQL';
INSERT INTO lxnt_probe VALUES ('lxnt-adminer-19-restart');
COMMIT;
SQL;
    page($sql, ['token' => token($form), 'query' => $query, 'error_stops' => 1]);
    $form = page($sql);
} elseif ($argv[1] !== 'read') {
    throw new InvalidArgumentException('Expected commit or read');
}
$result = page($sql, ['token' => token($form), 'query' => 'SELECT marker FROM lxnt_probe']);
// 查询文本不含预期值。只检查结果单元格，避免匹配 SQL 历史。
if ($result->query("//td[normalize-space(.)='lxnt-adminer-19-restart']")->length !== 1) {
    throw new RuntimeException('Expected the committed row in Adminer');
}
echo "Adminer $argv[1] at db: lxnt-adminer-19-restart\n";
