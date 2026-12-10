<?php

use Artprima\PrometheusMetricsBundle\ArtprimaPrometheusMetricsBundle;
use Artprima\PrometheusMetricsBundle\Controller\MetricsController;
use Symfony\Bundle\FrameworkBundle\FrameworkBundle;
use Symfony\Bundle\FrameworkBundle\Kernel\MicroKernelTrait;
use Symfony\Component\DependencyInjection\Loader\Configurator\ContainerConfigurator;
use Symfony\Component\HttpFoundation\Request;
use Symfony\Component\HttpFoundation\Response;
use Symfony\Component\HttpKernel\Kernel;
use Symfony\Component\Routing\Loader\Configurator\RoutingConfigurator;

require __DIR__.'/vendor/autoload.php';

final class SmokeKernel extends Kernel
{
    use MicroKernelTrait;

    public function registerBundles(): iterable
    {
        yield new FrameworkBundle();
        yield new ArtprimaPrometheusMetricsBundle();
    }

    public function getCacheDir(): string
    {
        return getenv('SMOKE_RUN').'/cache';
    }

    protected function configureContainer(ContainerConfigurator $container): void
    {
        $container->extension('framework', ['secret' => 'disposable-local-fixture', 'http_method_override' => false]);
        $container->extension('artprima_prometheus_metrics', [
            'namespace' => 'smoke',
            'ignored_routes' => ['metrics'],
            'storage' => ['type' => 'apcu'],
        ]);
    }

    protected function configureRoutes(RoutingConfigurator $routes): void
    {
        $routes->add('metrics', '/metrics')->controller(MetricsController::class.'::prometheus');
        foreach (['ok', 'error', 'exception'] as $case) {
            $routes->add($case, '/'.$case)->controller(SmokeController::class.'::respond')->defaults(['case' => $case]);
        }
    }
}

final class SmokeController
{
    public function respond(string $case): Response
    {
        if ($case === 'exception') {
            throw new RuntimeException('Intentional fixture exception');
        }
        return new Response($case, $case === 'error' ? 500 : 200);
    }
}

$kernel = new SmokeKernel('prod', false);
$request = Request::createFromGlobals();
$response = $kernel->handle($request);
$response->send();
$kernel->terminate($request, $response);
