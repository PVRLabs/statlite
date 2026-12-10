<?php

use Illuminate\Foundation\Application;
use Illuminate\Http\Request;
use Illuminate\Support\Facades\Route;

require __DIR__.'/vendor/autoload.php';

$manifest = json_decode(file_get_contents(__DIR__.'/vendor/saimaz/laravel-prometheus/composer.json'), true, flags: JSON_THROW_ON_ERROR);
$app = Application::configure(basePath: __DIR__)
    ->withRouting(using: function () {
        Route::get('/item/{status}', fn (string $status) => response('Item', (int) $status))
            ->whereIn('status', ['200', '400', '404', '500']);
    })
    ->withMiddleware()
    ->withProviders($manifest['extra']['laravel']['providers'])
    ->withExceptions()
    ->create();

$app->handleRequest(Request::capture());
