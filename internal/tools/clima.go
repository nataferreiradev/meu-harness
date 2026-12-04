package tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"meu-harness/internal/llm"
)

// Clima busca o tempo atual e a previsão de uma cidade na Open-Meteo
// (https://open-meteo.com), que é gratuita e não precisa de chave.
//
// São duas chamadas HTTP:
//  1. Geocoding: nome da cidade -> latitude/longitude
//  2. Forecast:  latitude/longitude -> clima
type Clima struct {
	HTTP *http.Client
}

func NewClima() *Clima {
	return &Clima{HTTP: &http.Client{Timeout: 15 * time.Second}}
}

func (c *Clima) Spec() llm.ToolSpec {
	return llm.ToolSpec{
		Name: "buscar_clima",
		Description: "Busca o clima atual e a previsão dos próximos dias para uma cidade. " +
			"Use sempre que o usuário perguntar sobre tempo, temperatura, chuva ou vento em algum lugar. " +
			"Temperaturas em °C, vento em km/h, chuva em mm.",
		Parameters: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"cidade": map[string]any{
					"type":        "string",
					"description": "Só o nome da cidade, sem estado ou país. Ex.: 'Curitiba', 'Lisboa'.",
				},
				"dias": map[string]any{
					"type":        "integer",
					"description": "Quantos dias de previsão, de 1 a 7. Padrão: 3.",
					"minimum":     1,
					"maximum":     7,
				},
			},
			"required": []string{"cidade"},
		},
	}
}

func (c *Clima) Run(ctx context.Context, args map[string]any) (string, error) {
	// Os argumentos chegam como JSON decodificado: strings viram string,
	// números viram float64. Validamos tudo — o modelo pode errar.
	cidade, _ := args["cidade"].(string)
	cidade = strings.TrimSpace(cidade)
	if cidade == "" {
		return "", errors.New("argumento 'cidade' é obrigatório")
	}
	dias := 3
	if d, ok := args["dias"].(float64); ok {
		dias = min(max(int(d), 1), 7)
	}

	local, err := c.geocodificar(ctx, cidade)
	if err != nil {
		return "", err
	}
	prev, err := c.previsao(ctx, local, dias)
	if err != nil {
		return "", err
	}

	// Devolvemos JSON: o modelo lê dados estruturados melhor do que texto
	// solto, e ele mesmo escreve a resposta final em linguagem natural.
	out, err := json.Marshal(prev)
	if err != nil {
		return "", err
	}
	return string(out), nil
}

// --- 1. Geocoding ---------------------------------------------------------

type local struct {
	Nome      string  `json:"name"`
	Estado    string  `json:"admin1"`
	Pais      string  `json:"country"`
	Latitude  float64 `json:"latitude"`
	Longitude float64 `json:"longitude"`
}

func (c *Clima) geocodificar(ctx context.Context, cidade string) (local, error) {
	q := url.Values{
		"name":     {cidade},
		"count":    {"1"},
		"language": {"pt"},
		"format":   {"json"},
	}
	var resp struct {
		Results []local `json:"results"`
	}
	if err := c.getJSON(ctx, "https://geocoding-api.open-meteo.com/v1/search?"+q.Encode(), &resp); err != nil {
		return local{}, fmt.Errorf("geocoding: %w", err)
	}
	if len(resp.Results) == 0 {
		return local{}, fmt.Errorf("cidade %q não encontrada", cidade)
	}
	return resp.Results[0], nil
}

// --- 2. Previsão ----------------------------------------------------------

type previsao struct {
	Local  string     `json:"local"`
	Agora  agora      `json:"agora"`
	Diaria []diaPrevi `json:"previsao"`
}

type agora struct {
	Horario         string  `json:"horario"`
	Condicao        string  `json:"condicao"`
	Temperatura     float64 `json:"temperatura_c"`
	Sensacao        float64 `json:"sensacao_c"`
	Umidade         float64 `json:"umidade_pct"`
	Precipitacao    float64 `json:"precipitacao_mm"`
	VelocidadeVento float64 `json:"vento_kmh"`
}

type diaPrevi struct {
	Data       string  `json:"data"`
	Condicao   string  `json:"condicao"`
	Minima     float64 `json:"min_c"`
	Maxima     float64 `json:"max_c"`
	ChanceChuv float64 `json:"chance_chuva_pct"`
}

func (c *Clima) previsao(ctx context.Context, l local, dias int) (previsao, error) {
	q := url.Values{
		"latitude":      {fmt.Sprint(l.Latitude)},
		"longitude":     {fmt.Sprint(l.Longitude)},
		"current":       {"temperature_2m,apparent_temperature,relative_humidity_2m,precipitation,weather_code,wind_speed_10m"},
		"daily":         {"weather_code,temperature_2m_min,temperature_2m_max,precipitation_probability_max"},
		"timezone":      {"auto"},
		"forecast_days": {fmt.Sprint(dias)},
	}

	// Formato da resposta da Open-Meteo: "current" é um objeto,
	// "daily" é um objeto de arrays paralelos (um índice por dia).
	var resp struct {
		Current struct {
			Time          string  `json:"time"`
			Temperature   float64 `json:"temperature_2m"`
			Apparent      float64 `json:"apparent_temperature"`
			Humidity      float64 `json:"relative_humidity_2m"`
			Precipitation float64 `json:"precipitation"`
			WeatherCode   int     `json:"weather_code"`
			WindSpeed     float64 `json:"wind_speed_10m"`
		} `json:"current"`
		Daily struct {
			Time        []string  `json:"time"`
			WeatherCode []int     `json:"weather_code"`
			Min         []float64 `json:"temperature_2m_min"`
			Max         []float64 `json:"temperature_2m_max"`
			RainChance  []float64 `json:"precipitation_probability_max"`
		} `json:"daily"`
	}
	if err := c.getJSON(ctx, "https://api.open-meteo.com/v1/forecast?"+q.Encode(), &resp); err != nil {
		return previsao{}, fmt.Errorf("previsão: %w", err)
	}

	nome := l.Nome
	if l.Estado != "" {
		nome += ", " + l.Estado
	}
	if l.Pais != "" {
		nome += ", " + l.Pais
	}

	p := previsao{
		Local: nome,
		Agora: agora{
			Horario:         resp.Current.Time,
			Condicao:        descreverCodigo(resp.Current.WeatherCode),
			Temperatura:     resp.Current.Temperature,
			Sensacao:        resp.Current.Apparent,
			Umidade:         resp.Current.Humidity,
			Precipitacao:    resp.Current.Precipitation,
			VelocidadeVento: resp.Current.WindSpeed,
		},
	}
	d := resp.Daily
	for i := range d.Time {
		if i >= len(d.WeatherCode) || i >= len(d.Min) || i >= len(d.Max) || i >= len(d.RainChance) {
			break
		}
		p.Diaria = append(p.Diaria, diaPrevi{
			Data:       d.Time[i],
			Condicao:   descreverCodigo(d.WeatherCode[i]),
			Minima:     d.Min[i],
			Maxima:     d.Max[i],
			ChanceChuv: d.RainChance[i],
		})
	}
	return p, nil
}

func (c *Clima) getJSON(ctx context.Context, u string, dst any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(dst)
}

// descreverCodigo traduz o código WMO que a Open-Meteo usa para o tempo.
// Tabela: https://open-meteo.com/en/docs (seção "WMO Weather interpretation codes")
func descreverCodigo(code int) string {
	switch code {
	case 0:
		return "céu limpo"
	case 1:
		return "predominantemente limpo"
	case 2:
		return "parcialmente nublado"
	case 3:
		return "nublado"
	case 45, 48:
		return "neblina"
	case 51, 53, 55:
		return "garoa"
	case 56, 57:
		return "garoa congelante"
	case 61:
		return "chuva fraca"
	case 63:
		return "chuva moderada"
	case 65:
		return "chuva forte"
	case 66, 67:
		return "chuva congelante"
	case 71, 73, 75, 77:
		return "neve"
	case 80, 81:
		return "pancadas de chuva"
	case 82:
		return "pancadas de chuva fortes"
	case 85, 86:
		return "pancadas de neve"
	case 95:
		return "trovoada"
	case 96, 99:
		return "trovoada com granizo"
	default:
		return fmt.Sprintf("código %d", code)
	}
}
