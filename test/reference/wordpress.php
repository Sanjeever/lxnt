<?php
const SITE = 'http://127.0.0.1:8080';
const PUBLICATION = '.tmp/wordpress-mysql/publication.json';
const BODY = 'LXNT WordPress post stored in MySQL.';
const ATTACHMENT = "LXNT WordPress upload stored in wp-content.\n";

function request(CurlHandle $client, string $url, int $expected = 200, ?string $data = null, array $headers = []): string {
    // 服务端返回的文章和附件地址也必须指向原回环端口。禁止跟随重定向。
    if (!str_starts_with($url, SITE . '/')) {
        throw new RuntimeException('Unexpected WordPress URL');
    }
    curl_setopt_array($client, [
        CURLOPT_URL => $url,
        CURLOPT_RETURNTRANSFER => true,
        CURLOPT_PROXY => '',
        CURLOPT_TIMEOUT => 30,
        CURLOPT_HTTPHEADER => $headers,
    ]);
    if ($data === null) {
        curl_setopt($client, CURLOPT_HTTPGET, true);
    } else {
        curl_setopt($client, CURLOPT_POSTFIELDS, $data);
    }
    $body = curl_exec($client);
    $status = curl_getinfo($client, CURLINFO_RESPONSE_CODE);
    if ($body === false || $status !== $expected) {
        throw new RuntimeException("WordPress $url expected HTTP $expected, got $status " . curl_error($client));
    }
    return $body;
}

function page(string $html): DOMXPath {
    $doc = new DOMDocument();
    $doc->loadHTML($html, LIBXML_NONET | LIBXML_NOERROR | LIBXML_NOWARNING);
    return new DOMXPath($doc);
}

if ($argv[1] === 'publish') {
    $client = curl_init();
    curl_setopt($client, CURLOPT_COOKIEFILE, '');
    $install = SITE . '/wp-admin/install.php';
    $setup = page(request($client, "$install?step=1"));
    if (!$setup->query("//form[@id='setup']//input[@name='weblog_title']")->length) {
        throw new RuntimeException('Expected a fresh WordPress installation');
    }
    $password = bin2hex(random_bytes(20));
    $result = page(request($client, "$install?step=2", 200, http_build_query([
        'weblog_title' => 'LXNT WordPress',
        'user_name' => 'publisher',
        'admin_password' => $password,
        'admin_password2' => $password,
        'admin_email' => 'publisher@example.test',
        'blog_public' => 1,
    ])));
    if (!$result->query("//a[contains(@href, 'wp-login.php')]")->length) {
        throw new RuntimeException('WordPress installation did not offer login');
    }
    $login = SITE . '/wp-login.php';
    request($client, $login);
    request($client, $login, 302, http_build_query([
        'log' => 'publisher', 'pwd' => $password, 'testcookie' => 1,
    ]));
    $nonce = request($client, SITE . '/wp-admin/admin-ajax.php?action=rest-nonce');
    if (!preg_match('/^[a-z0-9]{10}$/iD', $nonce)) {
        throw new RuntimeException('Missing WordPress REST nonce after login');
    }
    $api = SITE . '/?rest_route=/wp/v2/';
    $media = json_decode(request($client, $api . 'media', 201, ATTACHMENT, [
        "X-WP-Nonce: $nonce",
        'Content-Type: text/plain',
        'Content-Disposition: attachment; filename="lxnt-upload.txt"',
    ]), true, 512, JSON_THROW_ON_ERROR);
    $file = $media['source_url'];
    $post = json_decode(request($client, $api . 'posts', 201, json_encode([
        'title' => 'LXNT replacement check',
        'content' => '<p>' . BODY . '</p><p><a href="' . htmlspecialchars($file) . '">Download LXNT upload</a></p>',
        'status' => 'publish',
    ], JSON_THROW_ON_ERROR), ["X-WP-Nonce: $nonce", 'Content-Type: application/json']), true, 512, JSON_THROW_ON_ERROR);
    if ($post['status'] !== 'publish') {
        throw new RuntimeException('Expected a published WordPress post');
    }
    if (file_put_contents(PUBLICATION, json_encode([$post['link'], $file], JSON_THROW_ON_ERROR)) === false) {
        throw new RuntimeException('Could not record WordPress URLs');
    }
} elseif ($argv[1] !== 'read') {
    throw new InvalidArgumentException('Expected publish or read');
}

// 两次都从原链接匿名访问，读回阶段不安装、不登录、不上传。
[$url, $file] = json_decode(file_get_contents(PUBLICATION), true, 512, JSON_THROW_ON_ERROR);
$reader = curl_init();
$article = page(request($reader, $url));
if (!$article->query("//p[normalize-space(.)='" . BODY . "']")->length ||
    $article->evaluate("string(//a[normalize-space(.)='Download LXNT upload']/@href)") !== $file) {
    throw new RuntimeException('Missing WordPress post body or attachment link');
}
if (request($reader, $file) !== ATTACHMENT) {
    throw new RuntimeException('WordPress attachment bytes differ');
}
echo "WordPress $argv[1] verified public post $url and attachment $file\n";
